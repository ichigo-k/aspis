package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type state struct{ N int }

func TestUpdateAndPerms(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "s.json")
	for i := 0; i < 3; i++ {
		if err := Update(p, func(s *state) error { s.N++; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	var s state
	if err := Load(p, &s); err != nil || s.N != 3 {
		t.Fatalf("got %+v %v", s, err)
	}
	if err := Update(p, func(s *state) error { s.N = 99; return errors.New("abort") }); err == nil {
		t.Fatal("want error")
	}
	_ = Load(p, &s)
	if s.N != 3 {
		t.Fatal("failed update must not save")
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(p)
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("perm %v", fi.Mode().Perm())
		}
	}
}

func TestLoadMissing(t *testing.T) {
	s := state{N: 7}
	if err := Load(filepath.Join(t.TempDir(), "nope.json"), &s); err != nil || s.N != 7 {
		t.Fatal("missing file should be a no-op")
	}
}
