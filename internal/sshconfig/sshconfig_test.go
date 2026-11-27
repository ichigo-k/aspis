package sshconfig

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newStore(t *testing.T) Store { return Store{Dir: filepath.Join(t.TempDir(), ".ssh")} }

func TestAddListRemove(t *testing.T) {
	s := newStore(t)
	if err := s.Add(Server{Name: "web", User: "root", Host: "10.0.0.5", Port: 2222}); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(Server{Name: "db", Host: "db.example.com"}); err != nil {
		t.Fatal(err)
	}
	all, err := s.List()
	if err != nil || len(all) != 2 {
		t.Fatalf("list=%v err=%v", all, err)
	}
	if all[0].Name != "db" || all[1] != (Server{Name: "web", User: "root", Host: "10.0.0.5", Port: 2222}) {
		t.Fatalf("got %+v", all)
	}
	if err := s.Remove("db"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("db"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	if err := s.Remove("db"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestDuplicateRejected(t *testing.T) {
	s := newStore(t)
	_ = s.Add(Server{Name: "a", Host: "h"})
	if err := s.Add(Server{Name: "a", Host: "h2"}); !errors.Is(err, ErrExists) {
		t.Fatalf("want ErrExists, got %v", err)
	}
}

func TestListMissingFileIsEmpty(t *testing.T) {
	all, err := newStore(t).List()
	if err != nil || len(all) != 0 {
		t.Fatalf("all=%v err=%v", all, err)
	}
}

func TestIncludeAddedOnceAndUserConfigKept(t *testing.T) {
	s := newStore(t)
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	orig := "Host mine\n    HostName 1.2.3.4\n"
	cfg := filepath.Join(s.Dir, "config")
	if err := os.WriteFile(cfg, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = s.Add(Server{Name: "a", Host: "h"})
	_ = s.Add(Server{Name: "b", Host: "h"})

	got, _ := os.ReadFile(cfg)
	if !strings.HasPrefix(string(got), "Include aspis_config\n") || !strings.HasSuffix(string(got), orig) {
		t.Fatalf("config = %q", got)
	}
	if strings.Count(string(got), "Include aspis_config") != 1 {
		t.Fatalf("include repeated: %q", got)
	}
	bak, err := os.ReadFile(filepath.Join(s.Dir, "config.aspis.bak"))
	if err != nil || string(bak) != orig {
		t.Fatalf("backup = %q err=%v", bak, err)
	}
}

func TestRejectsUnsafeValues(t *testing.T) {
	s := newStore(t)
	bad := []Server{
		{Name: "-oProxyCommand=x", Host: "h"},
		{Name: "a b", Host: "h"},
		{Name: "a", Host: "-oProxyCommand=calc"},
		{Name: "a", Host: "h\nHost *"},
		{Name: "a", Host: "h", User: "x y"},
		{Name: "a", Host: "h", User: "-l"},
		{Name: "a", Host: "h", Port: 70000},
		{Name: "", Host: "h"},
	}
	for _, v := range bad {
		if err := s.Add(v); err == nil {
			t.Errorf("accepted %+v", v)
		}
	}
	if all, _ := s.List(); len(all) != 0 {
		t.Fatalf("saved %v", all)
	}
}

func TestParseTarget(t *testing.T) {
	u, h, err := ParseTarget("root@example.com")
	if err != nil || u != "root" || h != "example.com" {
		t.Fatalf("%q %q %v", u, h, err)
	}
	u, h, err = ParseTarget("example.com")
	if err != nil || u != "" || h != "example.com" {
		t.Fatalf("%q %q %v", u, h, err)
	}
	for _, bad := range []string{"@h", "u@", "u@-h", "u@h h", ""} {
		if _, _, err := ParseTarget(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
