package core

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"strings"
)

//go:embed template.yaml
var templateSrc string

//go:embed guard.yaml
var guardSrc string

//go:embed bot/index.py
var botSrc string

//go:embed policy.json
var Policy string

// Version은 템플릿과 봇 코드가 바뀌면 달라진다. 설치된 스택과 비교해 업데이트가 필요한지 안다.
var Version = short(templateSrc + botSrc)

// GuardVersion은 요금 제한 템플릿이 바뀌면 달라진다.
var GuardVersion = short(guardSrc)

func short(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:6])
}

func GuardTemplate() string { return strings.Replace(guardSrc, "__VERSION__", GuardVersion, 1) }

// Template은 봇 코드가 들어간 CloudFormation 템플릿이다. JSON 문자열은 그대로 YAML 문자열로 쓸 수 있다.
func Template() string {
	code, _ := json.Marshal(botSrc)
	return strings.NewReplacer("__CODE__", string(code), "__VERSION__", Version).Replace(templateSrc)
}
