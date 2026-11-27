package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func runEnv(t *testing.T, env *Env, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	env.Stdin, env.Stdout, env.Stderr = strings.NewReader(""), &out, &errb
	code := New().Run(env, args)
	return code, out.String(), errb.String()
}

func TestAddLsRmConnect(t *testing.T) {
	var sshArgs []string
	env := &Env{
		SSHDir: filepath.Join(t.TempDir(), ".ssh"),
		Exec:   func(_ string, a []string) error { sshArgs = a; return nil },
	}

	if code, out, _ := runEnv(t, env, "ls"); code != 0 || !strings.Contains(out, "no servers") {
		t.Fatalf("empty ls: %d %q", code, out)
	}
	if code, _, errs := runEnv(t, env, "add", "web", "root@10.0.0.5", "-p", "2222"); code != 0 {
		t.Fatalf("add: %d %q", code, errs)
	}
	code, out, _ := runEnv(t, env, "ls")
	if code != 0 || !strings.Contains(out, "web") || !strings.Contains(out, "root@10.0.0.5:2222") {
		t.Fatalf("ls: %d %q", code, out)
	}
	if code, _, errs := runEnv(t, env, "web"); code != 0 || len(sshArgs) != 1 || sshArgs[0] != "web" {
		t.Fatalf("connect: %d %q args=%v", code, errs, sshArgs)
	}
	if code, _, _ := runEnv(t, env, "rm", "web"); code != 0 {
		t.Fatalf("rm: %d", code)
	}
	if code, _, errs := runEnv(t, env, "web"); code != 1 || !strings.Contains(errs, "no such server") {
		t.Fatalf("connect after rm: %d %q", code, errs)
	}
}

func TestAddFlagBeforeName(t *testing.T) {
	env := &Env{SSHDir: filepath.Join(t.TempDir(), ".ssh")}
	if code, _, errs := runEnv(t, env, "add", "-p", "2200", "x", "u@h"); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if _, out, _ := runEnv(t, env, "ls"); !strings.Contains(out, ":2200") {
		t.Fatalf("ls: %q", out)
	}
}

func TestAddRejectsCommandNameAndBadArgs(t *testing.T) {
	env := &Env{SSHDir: filepath.Join(t.TempDir(), ".ssh")}
	if code, _, errs := runEnv(t, env, "add", "ls", "u@h"); code != 1 || !strings.Contains(errs, "asp command") {
		t.Fatalf("reserved: %d %q", code, errs)
	}
	if code, _, _ := runEnv(t, env, "add", "only-one"); code != 2 {
		t.Fatalf("usage: %d", code)
	}
	if code, _, _ := runEnv(t, env, "add", "x", "u@-bad"); code != 1 {
		t.Fatalf("bad host: %d", code)
	}
}
