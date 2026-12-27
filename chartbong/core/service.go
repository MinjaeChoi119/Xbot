// Package core는 차트응원봉이 AWS에 하는 모든 일을 담는다.
//
// 이름이 chartbong- 으로 시작하는 것만 만들고, 고치고, 지운다.
package core

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	cft "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/scheduler"
	sct "github.com/aws/aws-sdk-go-v2/service/scheduler/types"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	sst "github.com/aws/aws-sdk-go-v2/service/ssm/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

const (
	region = "ap-northeast-2" // 서울. 한국 음원 사이트를 읽기 때문에 고정한다.
	prefix = "chartbong-"
	root   = "/chartbong/"
)

var idRE = regexp.MustCompile(`^[a-z0-9]{8}$`)

type account struct {
	AccessKey string `json:"a"`
	SecretKey string `json:"s"`
}

// Config는 비밀이 아닌 설정이다. 봇이 돌 때마다 새로 읽으므로 저장하면 다음 글부터 바로 반영된다.
type Config struct {
	Name     string `json:"name"`
	Color    string `json:"color"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	VideoURL string `json:"video_url"`
	Hashtag  string `json:"hashtag"`
	Minute   int    `json:"minute"`
	// 유튜브 키가 저장돼 있는지만 알린다. 키 자체는 창으로 돌려보내지 않는다.
	HasYouTube bool `json:"has_youtube"`
}

type Secrets struct {
	APIKey       string `json:"x_api_key"`
	APISecret    string `json:"x_api_secret"`
	AccessToken  string `json:"x_access_token"`
	AccessSecret string `json:"x_access_secret"`
	YouTubeKey   string `json:"youtube_key"`
}

// KeyInput은 창에서 넣은 키다. CopyFrom이 있으면 그 그룹의 키를 가져온다.
// 빈 칸은 이미 저장된 값을 그대로 둔다는 뜻이다.
type KeyInput struct {
	Secrets
	CopyFrom string `json:"copyFrom"`
}

type Group struct {
	ID          string          `json:"id"`
	Status      string          `json:"status"` // ready, working, broken, deleting, undeleted
	On          bool            `json:"on"`
	Stopped     bool            `json:"stopped"` // 요금 제한으로 멈춤
	NeedsUpdate bool            `json:"needsUpdate"`
	Config      Config          `json:"config"`
	Last        json.RawMessage `json:"last"`
	tag         tagState
}

// tagState는 봇이 요금 태그를 켜 본 결과다(index.py의 turn_on_tag).
type tagState struct {
	Done  bool   `json:"done"`
	Tries int    `json:"tries"`
	Why   string `json:"why"`
}

type Service struct {
	mu     sync.RWMutex
	conn   *conn
	login  *pending
	guard  guardMemo
	list   sync.Mutex // Groups는 요금 제한도 맞추므로 한 번에 하나만 돈다
	usage  sync.Mutex
	making sync.Map // 설정은 저장했고 스택은 아직 만들기 전인 그룹
}

type conn struct {
	cfn *cloudformation.Client
	ssm *ssm.Client
	sch *scheduler.Client
	lam *lambda.Client
	sts *sts.Client
	iam *iam.Client
}

func ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 75*time.Second)
}

// ---------- 연결 ----------

func (a account) provider() aws.CredentialsProvider {
	return credentials.NewStaticCredentialsProvider(a.AccessKey, a.SecretKey, "")
}

func dial(p aws.CredentialsProvider) (*conn, error) {
	cfg, err := config.LoadDefaultConfig(context.Background(),
		config.WithRegion(region),
		config.WithSharedConfigFiles([]string{}),
		config.WithSharedCredentialsFiles([]string{}),
		config.WithCredentialsProvider(p))
	if err != nil {
		return nil, err
	}
	return &conn{
		cfn: cloudformation.NewFromConfig(cfg),
		ssm: ssm.NewFromConfig(cfg),
		sch: scheduler.NewFromConfig(cfg),
		// 글 올리기는 최대 60초 걸리고, 자동 재시도하면 두 번 올라갈 수 있다.
		lam: lambda.NewFromConfig(cfg, func(o *lambda.Options) { o.RetryMaxAttempts = 1 }),
		sts: sts.NewFromConfig(cfg),
		iam: iam.NewFromConfig(cfg),
	}, nil
}

func (s *Service) get() (*conn, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.conn == nil {
		return nil, errSignedOut
	}
	return s.conn, nil
}

func (s *Service) set(c *conn) {
	s.mu.Lock()
	s.conn = c
	s.guard = guardMemo{Guard: Guard{Status: "none"}}
	s.mu.Unlock()
}

// Restore는 이미 연결돼 있거나 저장해 둔 키가 있으면 true. 로그인은 저장하지 않으므로 새로 열면 다시 해야 한다.
func (s *Service) Restore() (bool, error) {
	if _, err := s.get(); err == nil {
		return true, nil
	}
	b, err := loadSecure()
	if err != nil {
		return false, errors.New("저장된 AWS 키를 읽지 못했어요. 키를 다시 넣어 주세요.")
	}
	var a account
	if len(b) == 0 || json.Unmarshal(b, &a) != nil {
		return false, nil
	}
	c, err := dial(a.provider())
	if err != nil {
		return false, err
	}
	s.set(c)
	return true, nil
}

// check는 키가 맞고 권한이 제대로 붙었는지 읽기만 하는 호출로 확인한다.
func (c *conn) check(x context.Context) error {
	if _, err := c.sts.GetCallerIdentity(x, &sts.GetCallerIdentityInput{}); err != nil {
		return friendly(err)
	}
	if _, err := c.cfn.DescribeStacks(x, &cloudformation.DescribeStacksInput{}); err != nil {
		return friendly(err)
	}
	_, err := c.params(x)
	return friendly(err)
}

// Alive는 AWS에 지금 닿는지 가볍게 확인한다.
func (s *Service) Alive() error {
	c, err := s.get()
	if err != nil {
		return err
	}
	x, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err = c.sts.GetCallerIdentity(x, &sts.GetCallerIdentityInput{})
	return friendly(err)
}

// Connect는 직접 만든 AWS 키로 연결한다. 로그인을 쓸 수 없을 때를 위한 예비 방법이다.
func (s *Service) Connect(accessKey, secretKey string) error {
	a := account{strings.TrimSpace(accessKey), strings.TrimSpace(secretKey)}
	if a.AccessKey == "" || a.SecretKey == "" {
		return errors.New("두 칸을 모두 채워 주세요.")
	}
	c, err := dial(a.provider())
	if err != nil {
		return friendly(err)
	}
	x, cancel := ctx()
	defer cancel()
	if err := c.check(x); err != nil {
		return err
	}
	b, _ := json.Marshal(a)
	if err := saveSecure(b); err != nil {
		return fmt.Errorf("키를 이 컴퓨터에 저장하지 못했어요: %w", err)
	}
	s.set(c)
	return nil
}

func (s *Service) Disconnect() error {
	s.set(nil)
	return clearSecure()
}

// ---------- 그룹 ----------

// params는 저장된 설정 전부다. 키는 이름만 있고 값은 비어 있다.
func (c *conn) params(x context.Context) (map[string]string, error) {
	out := map[string]string{}
	p := ssm.NewGetParametersByPathPaginator(c.ssm, &ssm.GetParametersByPathInput{
		Path: aws.String(root), Recursive: aws.Bool(true)})
	for p.HasMorePages() {
		page, err := p.NextPage(x)
		if err != nil {
			return nil, err
		}
		for _, v := range page.Parameters {
			name := strings.TrimPrefix(*v.Name, root)
			out[name] = ""
			if v.Type == sst.ParameterTypeString {
				out[name] = *v.Value
			}
		}
	}
	return out, nil
}

func stackStatus(s cft.StackStatus) string {
	switch s {
	case cft.StackStatusCreateComplete, cft.StackStatusUpdateComplete,
		cft.StackStatusUpdateCompleteCleanupInProgress, cft.StackStatusUpdateRollbackComplete:
		return "ready"
	case cft.StackStatusDeleteInProgress:
		return "deleting"
	case cft.StackStatusDeleteFailed:
		return "undeleted"
	case cft.StackStatusCreateInProgress, cft.StackStatusUpdateInProgress,
		cft.StackStatusUpdateRollbackInProgress, cft.StackStatusUpdateRollbackCompleteCleanupInProgress:
		return "working"
	}
	return "broken"
}

func (s *Service) Groups() ([]Group, error) {
	c, err := s.get()
	if err != nil {
		return nil, err
	}
	x, cancel := ctx()
	defer cancel()
	s.list.Lock()
	defer s.list.Unlock()

	params, err := c.params(x)
	if err != nil {
		return nil, friendly(err)
	}
	on := map[string]bool{}
	sp := scheduler.NewListSchedulesPaginator(c.sch, &scheduler.ListSchedulesInput{NamePrefix: aws.String(prefix)})
	for sp.HasMorePages() {
		page, err := sp.NextPage(x)
		if err != nil {
			return nil, friendly(err)
		}
		for _, v := range page.Schedules {
			on[strings.TrimPrefix(*v.Name, prefix)] = v.State == sct.ScheduleStateEnabled
		}
	}
	type item struct {
		at time.Time
		g  Group
	}
	var items []item
	var guard *cft.Stack
	p := cloudformation.NewDescribeStacksPaginator(c.cfn, &cloudformation.DescribeStacksInput{})
	for p.HasMorePages() {
		page, err := p.NextPage(x)
		if err != nil {
			return nil, friendly(err)
		}
		for _, st := range page.Stacks {
			if *st.StackName == guardStack && st.StackStatus != cft.StackStatusDeleteComplete {
				guard = &st
			}
			id, ok := strings.CutPrefix(*st.StackName, prefix)
			if !ok || !idRE.MatchString(id) || st.StackStatus == cft.StackStatusDeleteComplete {
				continue
			}
			g := Group{ID: id, Status: stackStatus(st.StackStatus), On: on[id], NeedsUpdate: output(&st, "Version") != Version}
			_ = json.Unmarshal([]byte(params[id+"/config"]), &g.Config)
			var state struct {
				Last json.RawMessage `json:"last"`
				Tag  tagState        `json:"tag"`
			}
			_ = json.Unmarshal([]byte(params[id+"/state"]), &state)
			g.Last, g.tag = state.Last, state.Tag
			items = append(items, item{aws.ToTime(st.CreationTime), g})
		}
	}
	slices.SortStableFunc(items, func(a, b item) int { return a.at.Compare(b.at) })
	stopped, _ := c.stopped(x, guard)
	out := make([]Group, 0, len(items))
	for _, i := range items {
		i.g.Stopped = stopped[roleOf(i.g.ID)]
		out = append(out, i.g)
	}
	// 봇은 지워졌는데 설정이나 키가 남은 그룹. 다시 지울 수 있게 보여 준다.
	busy := false
	for name := range params {
		id, _, _ := strings.Cut(name, "/")
		if !idRE.MatchString(id) || slices.ContainsFunc(out, func(g Group) bool { return g.ID == id }) {
			continue
		}
		if _, now := s.making.Load(id); now {
			busy = true
			continue
		}
		g := Group{ID: id, Status: "undeleted"}
		_ = json.Unmarshal([]byte(params[id+"/config"]), &g.Config)
		out = append(out, g)
	}
	if !busy {
		_, usage := params["usage"]
		s.mu.RLock()
		m, same := s.guard, s.conn == c
		s.mu.RUnlock()
		if same {
			c.syncGuard(x, &m, guard, out, usage)
			s.mu.Lock()
			if s.conn == c {
				s.guard = m
			}
			s.mu.Unlock()
		}
	}
	return out, nil
}

var (
	colors = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	linkRE = regexp.MustCompile(`(?i)https?://|www\.|\b[a-z0-9-]+\.(com|net|org|kr|jp|me|io|be|ly|gg|tv)\b`)
)

func clean(cfg *Config) error {
	for _, p := range []*string{&cfg.Name, &cfg.Title, &cfg.Artist, &cfg.VideoURL, &cfg.Hashtag} {
		*p = strings.TrimSpace(*p)
	}
	switch {
	case cfg.Name == "":
		return errors.New("그룹 이름을 적어 주세요.")
	case cfg.Title == "":
		return errors.New("노래 제목을 적어 주세요.")
	case !colors.MatchString(cfg.Color):
		return errors.New("응원 색을 골라 주세요.")
	case cfg.Minute < 0 || cfg.Minute > 59:
		return errors.New("올리는 시각은 0분부터 59분까지예요.")
	case linkRE.MatchString(cfg.Hashtag) || linkRE.MatchString(cfg.Title):
		return errors.New("글에 들어가는 칸에는 링크를 넣을 수 없어요. 링크가 있으면 글 하나 값이 10배 넘게 올라요.")
	case cfg.VideoURL != "" && !strings.Contains(cfg.VideoURL, "youtu"):
		return errors.New("유튜브 영상 주소를 넣어 주세요.")
	}
	return nil
}

func (c *conn) put(x context.Context, id, name string, v any, secret bool) error {
	return c.putRaw(x, root+id+"/"+name, v, secret)
}

func (c *conn) putRaw(x context.Context, name string, v any, secret bool) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	t := sst.ParameterTypeString
	if secret {
		t = sst.ParameterTypeSecureString
	}
	_, err = c.ssm.PutParameter(x, &ssm.PutParameterInput{
		Name: aws.String(name), Value: aws.String(string(b)), Type: t, Overwrite: aws.Bool(true)})
	return err
}

func (c *conn) secrets(x context.Context, id string) (Secrets, error) {
	var v Secrets
	r, err := c.ssm.GetParameter(x, &ssm.GetParameterInput{
		Name: aws.String(root + id + "/secrets"), WithDecryption: aws.Bool(true)})
	if hasCode(err, "ParameterNotFound") {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	return v, json.Unmarshal([]byte(*r.Parameter.Value), &v)
}

func merge(base Secrets, in Secrets) Secrets {
	pick := func(a, b string) string {
		if b = strings.TrimSpace(b); b != "" {
			return b
		}
		return a
	}
	return Secrets{pick(base.APIKey, in.APIKey), pick(base.APISecret, in.APISecret),
		pick(base.AccessToken, in.AccessToken), pick(base.AccessSecret, in.AccessSecret),
		pick(base.YouTubeKey, in.YouTubeKey)}
}

// resolveKeys는 저장할 키를 정한다. from은 바탕이 되는 그룹(복사할 그룹 또는 자기 자신)이다.
func (c *conn) resolveKeys(x context.Context, from string, in KeyInput) (Secrets, error) {
	var base Secrets
	if from != "" {
		if !idRE.MatchString(from) {
			return base, errors.New("키를 가져올 그룹을 찾지 못했어요.")
		}
		var err error
		if base, err = c.secrets(x, from); err != nil {
			return base, err
		}
	}
	k := merge(base, in.Secrets)
	if k.APIKey == "" || k.APISecret == "" || k.AccessToken == "" || k.AccessSecret == "" {
		return k, errors.New("X 키 네 칸을 모두 채워 주세요.")
	}
	return k, nil
}

func newID() string {
	const abc = "abcdefghijkmnpqrstuvwxyz23456789" // 32글자라 치우침이 없다
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = abc[b[i]%32]
	}
	return string(b)
}

func stackParams(id string, minute int, on bool) []cft.Parameter {
	state := "DISABLED"
	if on {
		state = "ENABLED"
	}
	kv := func(k, v string) cft.Parameter {
		return cft.Parameter{ParameterKey: aws.String(k), ParameterValue: aws.String(v)}
	}
	return []cft.Parameter{kv("BotId", id), kv("Minute", fmt.Sprint(minute)), kv("State", state)}
}

// Create는 설치를 시작하고 바로 돌아온다. 꺼진 채로 설치하므로 켜기 전에는 글이 올라가지 않는다.
func (s *Service) Create(cfg Config, keys KeyInput) (string, error) {
	c, err := s.get()
	if err != nil {
		return "", err
	}
	if err := clean(&cfg); err != nil {
		return "", err
	}
	x, cancel := ctx()
	defer cancel()
	k, err := c.resolveKeys(x, keys.CopyFrom, keys)
	if err != nil {
		return "", friendly(err)
	}
	cfg.HasYouTube = k.YouTubeKey != ""
	if s.Guard().Status == "stopped" {
		return "", errors.New("요금 제한으로 봇이 멈춰 있어서 새 그룹을 만들 수 없어요.")
	}
	id := newID()
	s.making.Store(id, true)
	defer s.making.Delete(id)
	if err = c.put(x, id, "config", cfg, false); err == nil {
		err = c.put(x, id, "secrets", k, true)
	}
	if err == nil {
		_, err = c.cfn.CreateStack(x, &cloudformation.CreateStackInput{
			StackName: aws.String(prefix + id), TemplateBody: aws.String(Template()),
			Parameters: stackParams(id, cfg.Minute, false), OnFailure: cft.OnFailureDelete,
			Capabilities: []cft.Capability{cft.CapabilityCapabilityNamedIam}})
	}
	if err != nil {
		_ = c.dropParams(id)
		return "", friendly(err)
	}
	return id, nil
}

type Progress struct {
	Status string `json:"status"` // ready, working, broken, deleting, undeleted, gone
	Done   int    `json:"done"`
	Total  int    `json:"total"`
	Reason string `json:"reason"`
}

// Progress는 설치·업데이트·삭제가 얼마나 됐는지 알려 준다. stackID가 아니라 이름으로 찾으므로 지워지면 gone이다.
func (s *Service) Progress(id string) (Progress, error) {
	p := Progress{Total: 6}
	c, err := s.get()
	if err != nil {
		return p, err
	}
	if !idRE.MatchString(id) {
		return p, errors.New("그룹을 찾지 못했어요.")
	}
	x, cancel := ctx()
	defer cancel()
	r, err := c.cfn.DescribeStacks(x, &cloudformation.DescribeStacksInput{StackName: aws.String(prefix + id)})
	if hasCode(err, "ValidationError") || (err == nil && (len(r.Stacks) == 0 || r.Stacks[0].StackStatus == cft.StackStatusDeleteComplete)) {
		p.Status = "gone"
		if err := c.dropParams(id); err != nil {
			p.Status, p.Reason = "undeleted", friendly(err).Error()
		}
		return p, nil
	}
	if err != nil {
		return p, friendly(err)
	}
	p.Status = stackStatus(r.Stacks[0].StackStatus)
	ev, err := c.cfn.DescribeStackEvents(x, &cloudformation.DescribeStackEventsInput{StackName: r.Stacks[0].StackId})
	if err == nil {
		for _, e := range ev.StackEvents { // 최신 것부터 온다
			isStack := aws.ToString(e.PhysicalResourceId) == aws.ToString(r.Stacks[0].StackId)
			if isStack && strings.HasSuffix(string(e.ResourceStatus), "_IN_PROGRESS") && aws.ToString(e.ResourceStatusReason) == "User Initiated" {
				break
			}
			if !isStack && strings.HasSuffix(string(e.ResourceStatus), "_COMPLETE") {
				p.Done++
			}
			reason := aws.ToString(e.ResourceStatusReason)
			if strings.HasSuffix(string(e.ResourceStatus), "_FAILED") && !strings.Contains(reason, "cancelled") {
				p.Reason = reason // 마지막에 남는 것이 가장 먼저 난 오류
			}
		}
	}
	p.Done = min(p.Done, p.Total)
	return p, nil
}

// dropParams는 설정, 키, 이전 순위를 지운다. 이미 없으면 그대로 성공이다.
func (c *conn) dropParams(id string) error {
	x, cancel := ctx()
	defer cancel()
	_, err := c.ssm.DeleteParameters(x, &ssm.DeleteParametersInput{
		Names: []string{root + id + "/config", root + id + "/secrets", root + id + "/state"}})
	return err
}

// editSchedule은 예약의 지금 값을 읽어 일부만 바꾼다.
func (c *conn) editSchedule(x context.Context, id string, edit func(*scheduler.UpdateScheduleInput)) error {
	g, err := c.sch.GetSchedule(x, &scheduler.GetScheduleInput{Name: aws.String(prefix + id)})
	if err != nil {
		return err
	}
	in := &scheduler.UpdateScheduleInput{
		Name: g.Name, GroupName: g.GroupName, Description: g.Description, State: g.State,
		ScheduleExpression: g.ScheduleExpression, ScheduleExpressionTimezone: g.ScheduleExpressionTimezone,
		FlexibleTimeWindow: g.FlexibleTimeWindow, Target: g.Target,
		StartDate: g.StartDate, EndDate: g.EndDate, KmsKeyArn: g.KmsKeyArn, ActionAfterCompletion: g.ActionAfterCompletion,
	}
	edit(in)
	_, err = c.sch.UpdateSchedule(x, in)
	return err
}

func (s *Service) withGroup(id string, f func(*conn, context.Context) error) error {
	c, err := s.get()
	if err != nil {
		return err
	}
	if !idRE.MatchString(id) {
		return errors.New("그룹을 찾지 못했어요.")
	}
	x, cancel := ctx()
	defer cancel()
	return friendly(f(c, x))
}

func (s *Service) Toggle(id string, on bool) error {
	return s.withGroup(id, func(c *conn, x context.Context) error {
		return c.editSchedule(x, id, func(in *scheduler.UpdateScheduleInput) {
			in.State = sct.ScheduleStateDisabled
			if on {
				in.State = sct.ScheduleStateEnabled
			}
		})
	})
}

func (s *Service) Save(id string, cfg Config, keys KeyInput) error {
	if err := clean(&cfg); err != nil {
		return err
	}
	return s.withGroup(id, func(c *conn, x context.Context) error {
		from := keys.CopyFrom
		if from == "" {
			from = id
		}
		k, err := c.resolveKeys(x, from, keys)
		if err != nil {
			return err
		}
		if keys.Secrets != (Secrets{}) || keys.CopyFrom != "" {
			if err := c.put(x, id, "secrets", k, true); err != nil {
				return err
			}
		}
		cfg.HasYouTube = k.YouTubeKey != ""
		if err := c.editSchedule(x, id, func(in *scheduler.UpdateScheduleInput) {
			in.ScheduleExpression = aws.String(fmt.Sprintf("cron(%d * * * ? *)", cfg.Minute))
		}); err != nil {
			return err
		}
		return c.put(x, id, "config", cfg, false)
	})
}

// Preview는 지금 순위를 읽어 글을 만들기만 하고 올리지 않는다.
func (s *Service) Preview(id string) (json.RawMessage, error) {
	return s.run(id, map[string]any{"preview": true})
}

// Post는 창에 보이는 글(Preview의 답에 지금 글을 담은 것)을 그대로 X에 올린다.
func (s *Service) Post(id string, show map[string]any) (json.RawMessage, error) {
	return s.run(id, map[string]any{"show": show})
}

func (s *Service) run(id string, event any) (json.RawMessage, error) {
	var out json.RawMessage
	err := s.withGroup(id, func(c *conn, x context.Context) error {
		if s.Guard().Status == "stopped" {
			return errors.New("요금 제한으로 봇이 멈춰 있어요.")
		}
		payload, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if err := s.count(c, x); err != nil {
			return err
		}
		r, err := c.lam.Invoke(x, &lambda.InvokeInput{FunctionName: aws.String(prefix + id), Payload: payload})
		if err != nil {
			return err
		}
		if r.FunctionError != nil {
			var e struct {
				Message string `json:"errorMessage"`
			}
			_ = json.Unmarshal(r.Payload, &e)
			return errors.New("봇이 멈췄어요. 조금 뒤에 다시 해 주세요. (" + e.Message + ")")
		}
		out = r.Payload
		return nil
	})
	return out, err
}

// Update는 설치된 봇을 이 프로그램에 든 새 버전으로 바꾼다. 켜짐 상태와 시각은 그대로 둔다.
func (s *Service) Update(id string) error {
	return s.withGroup(id, func(c *conn, x context.Context) error {
		g, err := c.sch.GetSchedule(x, &scheduler.GetScheduleInput{Name: aws.String(prefix + id)})
		if err != nil {
			return err
		}
		minute := 2
		if _, err := fmt.Sscanf(aws.ToString(g.ScheduleExpression), "cron(%d ", &minute); err != nil {
			return errors.New("예약 시각을 읽지 못했어요.")
		}
		_, err = c.cfn.UpdateStack(x, &cloudformation.UpdateStackInput{
			StackName: aws.String(prefix + id), TemplateBody: aws.String(Template()),
			Parameters:   stackParams(id, minute, g.State == sct.ScheduleStateEnabled),
			Capabilities: []cft.Capability{cft.CapabilityCapabilityNamedIam}})
		return err
	})
}

// Delete는 이 그룹의 람다, 예약, 역할, 로그, 설정, 키를 지우기 시작한다. 끝까지 지워졌는지는 Progress가 확인한다.
func (s *Service) Delete(id string) error {
	return s.withGroup(id, func(c *conn, x context.Context) error {
		if err := c.unstop(x, id); err != nil {
			return err
		}
		if _, err := c.cfn.DeleteStack(x, &cloudformation.DeleteStackInput{StackName: aws.String(prefix + id)}); err != nil {
			return err
		}
		_ = c.dropParams(id) // 못 지웠으면 Progress가 다시 지우고 알린다
		return nil
	})
}

// Policy는 사용자가 AWS 콘솔에 붙여넣을 권한이다.
func (s *Service) Policy() string { return Policy }
