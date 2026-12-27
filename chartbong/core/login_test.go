package core

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestSignInURL(t *testing.T) {
	var s Service
	u, err := s.LoginStart()
	if err != nil {
		t.Fatal(err)
	}
	defer s.LoginCancel()
	t.Log(u)
	p, err := url.Parse(u)
	if err != nil || p.Scheme != "https" || !strings.HasPrefix(p.Host, region+".") {
		t.Fatal("로그인 주소가 이상함: " + u)
	}
	if strings.ContainsAny(u, ";|`$\\<>*{}[]()~! ") {
		t.Fatal("Wails가 열지 않는 글자가 있음: " + u)
	}
	// 다른 페이지가 보낸 답은 받지 않는다.
	r, err := http.Get(p.Query().Get("redirect_uri") + "?code=evil&state=wrong")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusBadRequest || len(s.login.result) != 0 {
		t.Fatal("state가 다른 답을 받아들임")
	}
}

func TestDPoP(t *testing.T) {
	s, err := newSession("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	j, err := s.dpop("https://example.com/v1/token")
	if err != nil {
		t.Fatal(err)
	}
	i := strings.LastIndex(j, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(j[i+1:])
	sum := sha256.Sum256([]byte(j[:i]))
	if len(sig) != 64 || !ecdsa.Verify(&s.key.PublicKey, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("서명이 맞지 않음")
	}
}
