package core

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudformation"
	cft "github.com/aws/aws-sdk-go-v2/service/cloudformation/types"
	"github.com/aws/aws-sdk-go-v2/service/iam"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// 요금 제한: 이 프로그램이 만든 람다에서 돈이 나가기 시작하면 AWS 예산이 봇의 예약 역할에
// 거부 정책을 붙여 봇만 멈춘다. 그룹이 몇 개든 스택은 하나다.
const (
	guardStack = prefix + "guard"
	stopPolicy = "chartbong-guard-stop"
	dailyLimit = 1000
)

var kst = time.FixedZone("KST", 9*3600)

// Guard는 요금 제한이 지금 어떤 상태인지다.
type Guard struct {
	Status string `json:"status"` // none, making, on, failed, stopped
	Reason string `json:"reason"`
	// 예산이 봇 요금만 따로 세고 있는지: ok, wait(태그가 켜지기 전), no(이 계정에서는 안 됨)
	Counting string `json:"counting"`
}

type guardMemo struct {
	Guard
	tried   string // 이번에 켠 동안 이미 시도한 설정. 안 되는 일을 1분마다 되풀이하지 않는다.
	stackID string
}

func (s *Service) Guard() Guard {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.guard.Guard
}

func roleOf(id string) string { return prefix + id + "-schedule" }

// stopped는 요금 제한으로 멈춘 예약 역할들이다.
func (c *conn) stopped(x context.Context, st *cft.Stack) (map[string]bool, error) {
	out := map[string]bool{}
	arn := output(st, "StopPolicy")
	if arn == "" {
		return out, nil
	}
	p := iam.NewListEntitiesForPolicyPaginator(c.iam, &iam.ListEntitiesForPolicyInput{PolicyArn: aws.String(arn)})
	for p.HasMorePages() {
		page, err := p.NextPage(x)
		if err != nil {
			return out, err
		}
		for _, r := range page.PolicyRoles {
			out[aws.ToString(r.RoleName)] = true
		}
	}
	return out, nil
}

func output(st *cft.Stack, key string) string {
	if st != nil {
		for _, o := range st.Outputs {
			if aws.ToString(o.OutputKey) == key {
				return aws.ToString(o.OutputValue)
			}
		}
	}
	return ""
}

// syncGuard는 요금 제한을 지금 있는 그룹에 맞춘다. 첫 그룹이 생기면 만들고, 마지막 그룹이 지워지면 지운다.
func (c *conn) syncGuard(x context.Context, m *guardMemo, st *cft.Stack, groups []Group, usage bool) {
	fail := func(err error) { m.Guard = Guard{Status: "failed", Reason: friendly(err).Error()} }
	if len(groups) == 0 {
		m.Guard = Guard{Status: "none"}
		m.tried = ""
		if usage {
			_, _ = c.ssm.DeleteParameters(x, &ssm.DeleteParametersInput{Names: []string{root + "usage"}})
		}
		if st != nil && st.StackStatus != cft.StackStatusDeleteInProgress {
			_, _ = c.cfn.DeleteStack(x, &cloudformation.DeleteStackInput{StackName: aws.String(guardStack)})
		}
		return
	}
	var roles []string
	for _, g := range groups {
		if g.Stopped {
			m.Guard = Guard{Status: "stopped"}
			return
		}
		if g.Status == "ready" {
			roles = append(roles, roleOf(g.ID))
		}
	}
	if len(roles) == 0 {
		return
	}
	slices.Sort(roles)
	want := strings.Join(roles, ",")
	key := want + GuardVersion
	params := []cft.Parameter{{ParameterKey: aws.String("Roles"), ParameterValue: aws.String(want)}}
	caps := []cft.Capability{cft.CapabilityCapabilityNamedIam}

	if st == nil {
		if m.tried == key {
			if m.Status != "failed" {
				m.Guard = Guard{Status: "failed", Reason: c.whyFailed(x, m.stackID)}
			}
			return
		}
		m.tried = key
		r, err := c.cfn.CreateStack(x, &cloudformation.CreateStackInput{
			StackName: aws.String(guardStack), TemplateBody: aws.String(GuardTemplate()), Parameters: params,
			OnFailure: cft.OnFailureDelete, Capabilities: caps})
		if err != nil {
			fail(err)
			return
		}
		m.Guard, m.stackID = Guard{Status: "making"}, aws.ToString(r.StackId)
		return
	}
	m.stackID = aws.ToString(st.StackId)
	switch stackStatus(st.StackStatus) {
	case "working", "deleting":
		m.Guard = Guard{Status: "making"}
	case "ready":
		switch {
		case output(st, "Roles") == want && output(st, "Version") == GuardVersion:
			m.Guard = Guard{Status: "on", Counting: counting(groups)}
		case m.tried == key:
			if m.Status != "failed" {
				m.Guard = Guard{Status: "failed", Reason: c.whyFailed(x, m.stackID)}
			}
		default:
			m.tried = key
			if _, err := c.cfn.UpdateStack(x, &cloudformation.UpdateStackInput{
				StackName: aws.String(guardStack), TemplateBody: aws.String(GuardTemplate()),
				Parameters: params, Capabilities: caps}); err != nil {
				fail(err)
				return
			}
			m.Guard = Guard{Status: "making"}
		}
	default: // 만들다 만 것은 지우고 다음에 새로 만든다
		if m.tried == key && m.Status == "failed" {
			return
		}
		reason := c.whyFailed(x, m.stackID)
		if _, err := c.cfn.DeleteStack(x, &cloudformation.DeleteStackInput{StackName: aws.String(guardStack)}); err != nil {
			fail(err)
			return
		}
		m.Guard = Guard{Status: "making", Reason: reason}
	}
}

func counting(groups []Group) string {
	out := "wait"
	for _, g := range groups {
		if g.tag.Done {
			return "ok"
		}
		if g.tag.Tries >= 14 || strings.Contains(g.tag.Why, "AccessDenied") {
			out = "no"
		}
	}
	return out
}

// whyFailed는 스택에서 가장 먼저 난 오류다. 이미 지워진 스택도 ID로 찾을 수 있다.
func (c *conn) whyFailed(x context.Context, stackID string) string {
	why := ""
	if stackID == "" {
		return why
	}
	r, err := c.cfn.DescribeStackEvents(x, &cloudformation.DescribeStackEventsInput{StackName: aws.String(stackID)})
	if err != nil {
		return why
	}
	for _, e := range r.StackEvents { // 최신 것부터 온다
		reason := aws.ToString(e.ResourceStatusReason)
		if strings.HasSuffix(string(e.ResourceStatus), "_FAILED") && !strings.Contains(reason, "cancelled") {
			why = reason
		}
		if aws.ToString(e.PhysicalResourceId) == stackID && reason == "User Initiated" && !strings.HasPrefix(string(e.ResourceStatus), "DELETE") {
			break
		}
	}
	return why
}

// unstop은 멈춘 그룹을 지울 수 있게 거부 정책을 뗀다. 붙어 있으면 AWS가 역할을 지우지 못한다.
func (c *conn) unstop(x context.Context, id string) error {
	r, err := c.iam.ListAttachedRolePolicies(x, &iam.ListAttachedRolePoliciesInput{RoleName: aws.String(roleOf(id))})
	if err != nil {
		return nil // 역할이 이미 없다
	}
	for _, p := range r.AttachedPolicies {
		if aws.ToString(p.PolicyName) == stopPolicy {
			_, err := c.iam.DetachRolePolicy(x, &iam.DetachRolePolicyInput{RoleName: aws.String(roleOf(id)), PolicyArn: p.PolicyArn})
			return err
		}
	}
	return nil
}

// count는 창에서 봇을 돌린 횟수를 센다. 무료 사용량은 모든 그룹이 나눠 쓰므로 한데 모아 세고,
// 프로그램을 다시 깔아도 이어지게 AWS에 적는다. 한국 시각 0시에 새로 센다.
func (s *Service) count(c *conn, x context.Context) error {
	s.usage.Lock()
	defer s.usage.Unlock()
	var u struct {
		Day string `json:"day"`
		N   int    `json:"n"`
	}
	r, err := c.ssm.GetParameter(x, &ssm.GetParameterInput{Name: aws.String(root + "usage")})
	if err != nil && !hasCode(err, "ParameterNotFound") {
		return err
	}
	if err == nil {
		_ = json.Unmarshal([]byte(aws.ToString(r.Parameter.Value)), &u)
	}
	if day := time.Now().In(kst).Format(time.DateOnly); u.Day != day {
		u.Day, u.N = day, 0
	}
	if u.N >= dailyLimit {
		return errors.New("오늘은 실제 순위를 1,000번 불러와서 더 부를 수 없어요. 한국 시각 밤 12시가 지나면 다시 할 수 있어요.")
	}
	u.N++
	return c.putRaw(x, root+"usage", u, false)
}
