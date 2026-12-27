package core

import (
	"os"
	"testing"
)

func TestTemplateFits(t *testing.T) {
	b := Template()
	if len(b) > 51200 {
		t.Fatalf("템플릿이 %d바이트로 CloudFormation 한도(51200)를 넘음", len(b))
	}
	if p := os.Getenv("WRITE_TEMPLATE"); p != "" {
		_ = os.WriteFile(p, []byte(b), 0o644)
	}
	t.Log(len(b))
}

func TestClean(t *testing.T) {
	ok := Config{Name: "가", Title: "곡", Color: "#ffffff", Minute: 2}
	if err := clean(&ok); err != nil {
		t.Fatal(err, ok)
	}
	for _, h := range []string{"https://a.b/c", "#x example.com"} {
		c := ok
		c.Hashtag = h
		if clean(&c) == nil {
			t.Fatal("링크를 막지 못함: " + h)
		}
	}
}

func TestIDs(t *testing.T) {
	for range 1000 {
		if id := newID(); !idRE.MatchString(id) {
			t.Fatal(id)
		}
	}
}
