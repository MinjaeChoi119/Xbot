package core

import (
	"bytes"
	"testing"
)

func TestSecureRoundTrip(t *testing.T) {
	t.Setenv("AppData", t.TempDir())
	if b, err := loadSecure(); err != nil || b != nil {
		t.Fatal("처음에는 비어 있어야 함", b, err)
	}
	want := []byte(`{"a":"id","s":"비밀"}`)
	if err := saveSecure(want); err != nil {
		t.Fatal(err)
	}
	if got, err := loadSecure(); err != nil || !bytes.Equal(got, want) {
		t.Fatal(string(got), err)
	}
	if err := clearSecure(); err != nil {
		t.Fatal(err)
	}
	if b, err := loadSecure(); err != nil || b != nil {
		t.Fatal("지운 뒤에는 비어 있어야 함", b, err)
	}
}
