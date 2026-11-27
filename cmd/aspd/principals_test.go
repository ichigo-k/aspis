package main

import (
	"strings"
	"testing"
)

// H1: sshd must ask aspd at every certificate login.
func TestDropInAsksAspdForPrincipals(t *testing.T) {
	got, err := dropInText("/var/lib/aspd/ca/user_ca.pub", "/usr/local/bin/aspd", "/var/lib/aspd")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		// The program path must be bare: sshd refuses a quoted one.
		"AuthorizedPrincipalsCommand /usr/local/bin/aspd principals --state \"/var/lib/aspd\" %u\n",
		"TrustedUserCAKeys \"/var/lib/aspd/ca/user_ca.pub\"\n",
		"AuthorizedPrincipalsCommandUser root\n",
		"AuthorizedKeysFile .ssh/authorized_keys /etc/ssh/aspd-keys/%u\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("drop-in lacks %q:\n%s", want, got)
		}
	}
}

// N1/N7: data paths are quoted, the program path is bare, and a path that
// cannot be written safely is refused.
func TestDropInQuotesPaths(t *testing.T) {
	got, err := dropInText("/var/lib/a b/ca.pub", "/opt/aspd/aspd", "/var/lib/a b")
	if err != nil || !strings.Contains(got, `/opt/aspd/aspd principals --state "/var/lib/a b" %u`) {
		t.Fatalf("got %q, %v", got, err)
	}
	for _, bad := range []string{`/x"y`, "/x\ny", `/x\y`, "rel/aspd", "/opt/my aspd/aspd"} {
		if _, err := dropInText("/ca.pub", bad, "/var/lib/aspd"); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// N1: the state folder comes from the argument, and a wrong or missing one
// prints nothing (refuses) for an account aspd made.
func TestPrincipalsUsesStateArg(t *testing.T) {
	dir := t.TempDir()
	if err := runPrincipals(nil, []string{"--state", "rel", "bob"}); err == nil {
		t.Error("relative state dir accepted")
	}
	if err := runPrincipals(nil, []string{"--state", dir, "bob"}); err != nil {
		t.Errorf("valid call failed: %v", err)
	}
}

func TestPrincipalsRejectsBadArgs(t *testing.T) {
	for _, a := range [][]string{nil, {""}, {"a", "b"}, {"a b"}, {"a\nb"}} {
		if err := runPrincipals(nil, a); err == nil {
			t.Errorf("accepted %q", a)
		}
	}
}
