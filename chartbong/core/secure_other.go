//go:build !windows

package core

// 윈도우가 아닌 곳(개발용)에서는 디스크에 남기지 않는다.
var memory []byte

func saveSecure(b []byte) error   { memory = append([]byte(nil), b...); return nil }
func loadSecure() ([]byte, error) { return memory, nil }
func clearSecure() error          { memory = nil; return nil }
