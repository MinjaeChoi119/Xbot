package core

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/signin"
	"github.com/aws/aws-sdk-go-v2/service/signin/types"
	"github.com/aws/smithy-go/middleware"
	smithyrand "github.com/aws/smithy-go/rand"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// AWS 로그인. `aws login` 명령과 같은 흐름(OAuth 2.0 + PKCE + DPoP)이다.
// 브라우저에서 로그인하면 15분짜리 임시 키를 받고, 최대 12시간까지 새로 받는다.
// 로그인 정보는 메모리에만 있고 디스크에 쓰지 않는다. 프로그램을 닫으면 사라진다.

const (
	loginClient  = "arn:aws:signin:::devtools/same-device"
	callbackPath = "/oauth/callback"
	loginWait    = 10 * time.Minute
	expiryWindow = 2 * time.Minute // 임시 키가 끝나기 전에 미리 새로 받는다
)

// SignInURL은 시험할 때만 바꾼다. 비어 있으면 AWS SDK가 정한 로그인 주소를 쓴다.
var SignInURL = ""

var errSignedOut = errors.New("로그인이 풀렸어요. 다시 로그인해 주세요.")

func signInBase() (string, error) {
	if SignInURL != "" {
		return SignInURL, nil
	}
	e, err := signin.NewDefaultEndpointResolverV2().ResolveEndpoint(context.Background(),
		signin.EndpointParameters{Region: aws.String(region), IsControlPlane: aws.Bool(false)}.WithDefaults())
	return e.URI.String(), err
}

func randomText() string {
	b := make([]byte, 48)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func newUUID() (string, error) { return smithyrand.NewUUID(rand.Reader).GetUUID() }

// ---------- 임시 키 ----------

// session은 로그인 한 번을 뜻한다. 임시 키가 끝나 가면 SDK가 Retrieve를 불러 새로 받는다.
type session struct {
	client *signin.Client
	key    *ecdsa.PrivateKey

	mu      sync.Mutex
	refresh string
	creds   aws.Credentials
}

func newSession(base string) (*session, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	s := &session{key: key}
	s.client = signin.New(signin.Options{
		Region: region, BaseEndpoint: aws.String(base), Credentials: aws.AnonymousCredentials{},
		APIOptions: []func(*middleware.Stack) error{func(st *middleware.Stack) error {
			return st.Finalize.Add(middleware.FinalizeMiddlewareFunc("dpop", s.prove), middleware.After)
		}}})
	return s, nil
}

// prove는 요청마다 이 프로그램이 로그인한 당사자임을 증명하는 서명(RFC 9449)을 붙인다.
func (s *session) prove(x context.Context, in middleware.FinalizeInput, next middleware.FinalizeHandler) (
	middleware.FinalizeOutput, middleware.Metadata, error) {
	req, ok := in.Request.(*smithyhttp.Request)
	if !ok {
		return middleware.FinalizeOutput{}, middleware.Metadata{}, fmt.Errorf("unexpected request %T", in.Request)
	}
	proof, err := s.dpop(req.URL.String())
	if err != nil {
		return middleware.FinalizeOutput{}, middleware.Metadata{}, err
	}
	req.Header.Set("DPoP", proof)
	return next.HandleFinalize(x, in)
}

func (s *session) dpop(target string) (string, error) {
	point, err := s.key.PublicKey.Bytes() // 0x04, X 32바이트, Y 32바이트
	if err != nil {
		return "", err
	}
	b64 := base64.RawURLEncoding.EncodeToString
	header, err := json.Marshal(map[string]any{"typ": "dpop+jwt", "alg": "ES256",
		"jwk": map[string]string{"kty": "EC", "crv": "P-256", "x": b64(point[1:33]), "y": b64(point[33:])}})
	if err != nil {
		return "", err
	}
	id, err := newUUID()
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(map[string]any{
		"jti": id, "htm": http.MethodPost, "htu": target, "iat": time.Now().Unix()})
	if err != nil {
		return "", err
	}
	msg := b64(header) + "." + b64(payload)
	sum := sha256.Sum256([]byte(msg))
	r, v, err := ecdsa.Sign(rand.Reader, s.key, sum[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	v.FillBytes(sig[32:])
	return msg + "." + b64(sig), nil
}

func (s *session) token(x context.Context, body *types.CreateOAuth2TokenRequestBody) error {
	body.ClientId = aws.String(loginClient)
	out, err := s.client.CreateOAuth2Token(x, &signin.CreateOAuth2TokenInput{TokenInput: body})
	if err != nil {
		return err
	}
	t := out.TokenOutput
	if t == nil || t.AccessToken == nil || t.ExpiresIn == nil || t.RefreshToken == nil {
		return errors.New("AWS가 로그인 정보를 보내지 않았어요. 다시 로그인해 주세요.")
	}
	s.refresh = *t.RefreshToken // 한 번 쓰면 새것으로 바뀐다
	s.creds = aws.Credentials{
		AccessKeyID:     aws.ToString(t.AccessToken.AccessKeyId),
		SecretAccessKey: aws.ToString(t.AccessToken.SecretAccessKey),
		SessionToken:    aws.ToString(t.AccessToken.SessionToken),
		Source:          "ChartbongLogin", CanExpire: true,
		Expires: time.Now().Add(time.Duration(*t.ExpiresIn) * time.Second),
	}
	return nil
}

// Retrieve는 aws.CredentialsProvider다.
func (s *session) Retrieve(x context.Context) (aws.Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Until(s.creds.Expires) > expiryWindow {
		return s.creds, nil
	}
	err := s.token(x, &types.CreateOAuth2TokenRequestBody{
		GrantType: aws.String("refresh_token"), RefreshToken: aws.String(s.refresh)})
	if hasCode(err, "AccessDeniedException") || hasCode(err, "ValidationException") {
		return aws.Credentials{}, errSignedOut
	}
	return s.creds, err
}

// ---------- 브라우저 로그인 ----------

type callback struct{ code, problem string }

type pending struct {
	session  *session
	server   *http.Server
	verifier string
	redirect string
	result   chan callback
	cancel   chan struct{}
	once     sync.Once
}

func (p *pending) stop() {
	p.once.Do(func() { close(p.cancel) })
}

// LoginStart는 로그인 결과를 받을 준비를 하고, 브라우저로 열 주소를 돌려준다.
func (s *Service) LoginStart() (string, error) {
	s.LoginCancel()
	base, err := signInBase()
	if err != nil {
		return "", err
	}
	ses, err := newSession(base)
	if err != nil {
		return "", err
	}
	state, err := newUUID()
	if err != nil {
		return "", err
	}
	// 이 컴퓨터 안에서만 닿는 주소라 윈도우 방화벽 창이 뜨지 않는다.
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", errors.New("로그인 결과를 받을 준비를 하지 못했어요. 프로그램을 닫았다가 다시 열어 주세요.")
	}
	p := &pending{session: ses, verifier: randomText(), result: make(chan callback, 1), cancel: make(chan struct{}),
		redirect: fmt.Sprintf("http://127.0.0.1:%d%s", l.Addr().(*net.TCPAddr).Port, callbackPath)}
	p.server = &http.Server{Handler: p.handler(state), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = p.server.Serve(l) }()

	s.mu.Lock()
	s.login = p
	s.mu.Unlock()

	sum := sha256.Sum256([]byte(p.verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {loginClient}, "state": {state}, "scope": {"openid"},
		"redirect_uri": {p.redirect}, "code_challenge_method": {"SHA-256"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
	}
	return base + "/v1/authorize?" + q.Encode(), nil
}

// handler는 우리가 보낸 state가 붙은 답만 받는다. 다른 웹페이지가 보낸 요청은 버린다.
func (p *pending) handler(state string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+callbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "이 로그인은 이미 끝났어요. 차트응원봉에서 다시 로그인해 주세요.", http.StatusBadRequest)
			return
		}
		c := callback{q.Get("code"), q.Get("error")}
		title, text := "차트응원봉으로 돌아가 주세요", "이 창은 닫아도 돼요."
		if c.code == "" {
			title, text = "로그인하지 못했어요", "차트응원봉으로 돌아가서 다시 눌러 주세요."
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = fmt.Fprintf(w, loginPage, title, title, text)
		select {
		case p.result <- c:
		default:
		}
	})
	return mux
}

const loginPage = `<!doctype html><html lang="ko"><meta charset="utf-8"><title>%s</title>
<style>body{margin:0;min-height:100vh;display:grid;place-content:center;text-align:center;background:#eef1f8;color:#1c2136;font-family:"Malgun Gothic",sans-serif}h1{margin:0 0 10px;font-size:32px}p{margin:0;font-size:18px}</style>
<div><h1>%s</h1><p>%s</p></div></html>`

// LoginWait는 브라우저 로그인이 끝날 때까지 기다렸다가 연결한다. 그만두면 false.
func (s *Service) LoginWait() (bool, error) {
	s.mu.RLock()
	p := s.login
	s.mu.RUnlock()
	if p == nil {
		return false, nil
	}
	defer func() {
		p.stop()
		x, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = p.server.Shutdown(x) // 안내 화면을 다 보낸 뒤에 닫는다
	}()

	var c callback
	select {
	case c = <-p.result:
	case <-p.cancel:
		return false, nil
	case <-time.After(loginWait):
		return false, errors.New("10분 동안 로그인이 없어서 멈췄어요. 다시 눌러 주세요.")
	}
	if c.code == "" {
		return false, errors.New("AWS에서 로그인이 끝나지 않았어요. 다시 눌러 주세요. (" + c.problem + ")")
	}

	x, cancel := ctx()
	defer cancel()
	err := p.session.token(x, &types.CreateOAuth2TokenRequestBody{
		GrantType: aws.String("authorization_code"), Code: aws.String(c.code),
		CodeVerifier: aws.String(p.verifier), RedirectUri: aws.String(p.redirect)})
	var denied *types.AccessDeniedException
	if errors.As(err, &denied) {
		if denied.Error_ == types.OAuth2ErrorCodeInsufficientPermissions {
			return false, errors.New("이 AWS 사용자는 로그인 연결을 쓸 수 없어요. AWS에 가입한 이메일(루트 사용자)로 로그인해 주세요.")
		}
		return false, fmt.Errorf("AWS가 로그인을 받아 주지 않았어요. 다시 눌러 주세요. (%s)", denied.Error_)
	}
	if err != nil {
		return false, friendly(err)
	}
	conn, err := dial(aws.NewCredentialsCache(p.session, func(o *aws.CredentialsCacheOptions) { o.ExpiryWindow = expiryWindow }))
	if err != nil {
		return false, friendly(err)
	}
	if err := conn.check(x); err != nil {
		return false, err
	}
	select {
	case <-p.cancel: // 확인하는 사이에 그만둔 경우
		return false, nil
	default:
	}
	// 예전에 저장한 키가 남아 있으면 다음에 열 때 그 키로 연결되므로 지운다.
	if err := clearSecure(); err != nil {
		return false, fmt.Errorf("저장된 키를 지우지 못했어요: %w", err)
	}
	s.set(conn)
	return true, nil
}

// LoginCancel은 기다리는 로그인을 그만둔다.
func (s *Service) LoginCancel() {
	s.mu.Lock()
	p := s.login
	s.login = nil
	s.mu.Unlock()
	if p != nil {
		p.stop()
	}
}
