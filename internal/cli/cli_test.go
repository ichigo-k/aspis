package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestHelpListsEveryCommand(t *testing.T) {
	env := &Env{SSHDir: filepath.Join(t.TempDir(), ".ssh")}
	code, out, _ := runEnv(t, env, "help")
	if code != 0 {
		t.Fatal(code)
	}
	for _, c := range commands() {
		if !strings.Contains(out, "  "+c.Name) {
			t.Errorf("help missing %s", c.Name)
		}
	}
}

func TestStubsReportNotImplemented(t *testing.T) {
	app := New()
	if app.cmds["dash"].Run == nil {
		t.Fatal("dash has no Run")
	}
	env := &Env{SSHDir: filepath.Join(t.TempDir(), ".ssh")}
	if _, ok := registered["dash"]; ok {
		t.Skip("dash implemented")
	}
	if code, _, errs := runEnv(t, env, "dash", "x"); code != 1 || !strings.Contains(errs, "not implemented") {
		t.Fatalf("%d %q", code, errs)
	}
}

func TestUnknownOption(t *testing.T) {
	env := &Env{SSHDir: filepath.Join(t.TempDir(), ".ssh")}
	if code, _, _ := runEnv(t, env, "--bogus"); code != 2 {
		t.Fatal(code)
	}
}
