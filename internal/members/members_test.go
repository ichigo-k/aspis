package members

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/svc"
)

type ensureCall struct {
	Name  string
	Keys  []string
	Admin bool
}

type fakeAccounts struct {
	existing map[string]bool
	ensured  []ensureCall
	disabled []string
	failNext error
}

func (f *fakeAccounts) Exists(n string) bool { return f.existing[n] }
func (f *fakeAccounts) Ensure(n string, k []string, a bool) error {
	if f.failNext != nil {
		e := f.failNext
		f.failNext = nil
		return e
	}
	f.ensured = append(f.ensured, ensureCall{n, k, a})
	return nil
}
func (f *fakeAccounts) Disable(n string) error { f.disabled = append(f.disabled, n); return nil }

type fakeShield struct{ fails []string }

func (f *fakeShield) RecordFailure(ip, r string) { f.fails = append(f.fails, ip) }
func (f *fakeShield) Blocked(string) bool        { return false }

func pubLine(t *testing.T) string {
	t.Helper()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	k, _ := ssh.NewPublicKey(pub)
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

func setup(t *testing.T) (*Service, *fakeAccounts, *fakeShield, *time.Time) {
	t.Helper()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	sh := &fakeShield{}
	acc := &fakeAccounts{existing: map[string]bool{}}
	d := &svc.Deps{StateDir: t.TempDir(), Shield: sh, ServerName: "box", Now: func() time.Time { return now }}
	s := NewService(d, filepath.Join(d.StateDir, "members.json"), acc, nil)
	s.FetchID = fakeGitHubID
	return s, acc, sh, &now
}

var (
	owner  = rpc.Caller{Username: "root", Owner: true, Role: model.RoleAdmin}
	admin  = rpc.Caller{Username: "ann", Role: model.RoleAdmin}
	ctx    = context.Background()
	errBad = errors.New("boom")
)

func TestGithubInviteCreatesMemberAndStripsKeyOptions(t *testing.T) {
	s, acc, _, _ := setup(t)
	key := pubLine(t)
	s.Fetch = func(context.Context, string) ([]string, error) {
		return []string{`command="rm -rf /",no-pty ` + key + " comment", "junk line", ""}, nil
	}
	res, err := s.Invite(ctx, owner, "github:octocat", model.RoleUser, 0)
	if err != nil || res.Member == nil || res.Member.Name != "octocat" {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if len(acc.ensured) != 1 || acc.ensured[0].Name != "octocat" || acc.ensured[0].Admin {
		t.Fatalf("ensure calls: %+v", acc.ensured)
	}
	if got := acc.ensured[0].Keys; len(got) != 1 || got[0] != key {
		t.Fatalf("keys not cleaned: %q", got)
	}
	if res.Member.Keys != nil {
		t.Fatal("keys leaked in public member")
	}
}

func TestEmailInviteAcceptSingleUse(t *testing.T) {
	s, acc, sh, _ := setup(t)
	res, err := s.Invite(ctx, owner, "bob@example.com", model.RoleUser, 7*24*time.Hour)
	if err != nil || res.Code == "" {
		t.Fatalf("invite: %v %+v", err, res)
	}
	key := pubLine(t)
	a, err := s.Accept(ctx, res.Code, []byte(key), "1.2.3.4")
	if err != nil || a.User != "bob" || a.Role != model.RoleUser || a.ExpiresAt == nil || a.Server != "box" {
		t.Fatalf("accept: %v %+v", err, a)
	}
	if len(acc.ensured) != 1 || acc.ensured[0].Keys[0] != key {
		t.Fatalf("ensure: %+v", acc.ensured)
	}
	if _, err := s.Accept(ctx, res.Code, []byte(pubLine(t)), "1.2.3.4"); !errors.Is(err, ErrBadCode) && err != ErrBadCode {
		t.Fatalf("reuse: %v", err)
	}
	if len(sh.fails) != 1 {
		t.Fatalf("shield failures: %v", sh.fails)
	}
}

func TestWrongAndExpiredCode(t *testing.T) {
	s, _, sh, now := setup(t)
	res, _ := s.Invite(ctx, owner, "bob@example.com", model.RoleUser, 0)
	if _, err := s.Accept(ctx, "AAAA-BBBB", []byte(pubLine(t)), "9.9.9.9"); err != ErrBadCode {
		t.Fatalf("wrong code: %v", err)
	}
	*now = now.Add(CodeTTL + time.Second)
	if _, err := s.Accept(ctx, res.Code, []byte(pubLine(t)), "9.9.9.9"); err != ErrBadCode {
		t.Fatalf("expired code: %v", err)
	}
	if len(sh.fails) != 2 {
		t.Fatalf("shield failures: %v", sh.fails)
	}
}

func TestCodeNotStoredInPlainText(t *testing.T) {
	s, _, _, _ := setup(t)
	res, _ := s.Invite(ctx, owner, "bob@example.com", model.RoleUser, 0)
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		t.Fatal(err)
	}
	plain := strings.ReplaceAll(res.Code, "-", "")
	if strings.Contains(string(raw), res.Code) || strings.Contains(string(raw), plain) {
		t.Fatal("code found in store")
	}
}

func TestEnsureFailureOnAcceptKeepsCodeValid(t *testing.T) {
	s, acc, _, _ := setup(t)
	res, _ := s.Invite(ctx, owner, "bob@example.com", model.RoleUser, 0)
	key := []byte(pubLine(t))
	acc.failNext = errBad
	if _, err := s.Accept(ctx, res.Code, key, "1.1.1.1"); err != errBad {
		t.Fatalf("want boom, got %v", err)
	}
	if _, err := s.Accept(ctx, res.Code, key, "1.1.1.1"); err != nil {
		t.Fatalf("code should still work: %v", err)
	}
}

func TestAdminRulesNeedOwner(t *testing.T) {
	s, acc, _, _ := setup(t)
	s.Fetch = func(context.Context, string) ([]string, error) { return []string{pubLine(t)}, nil }
	if _, err := s.Invite(ctx, admin, "github:eve", model.RoleAdmin, 0); err == nil {
		t.Fatal("non-owner granted admin on invite")
	}
	if _, err := s.Invite(ctx, owner, "github:boss", model.RoleAdmin, 0); err != nil {
		t.Fatal(err)
	}
	if !acc.ensured[0].Admin {
		t.Fatal("admin flag not passed to Ensure")
	}
	if _, err := s.Invite(ctx, admin, "github:joe", model.RoleUser, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRole(ctx, admin, "joe", model.RoleAdmin); err == nil {
		t.Fatal("non-owner promoted to admin")
	}
	if err := s.SetRole(ctx, admin, "boss", model.RoleUser); err == nil {
		t.Fatal("non-owner demoted an admin")
	}
	if err := s.Revoke(admin, "boss"); err == nil {
		t.Fatal("non-owner removed an admin")
	}
	if err := s.SetRole(ctx, owner, "joe", model.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if err := s.SetRole(ctx, owner, "boss", model.RoleUser); err != nil {
		t.Fatal(err)
	}
}

func TestRevokeDisables(t *testing.T) {
	s, acc, _, _ := setup(t)
	s.Fetch = func(context.Context, string) ([]string, error) { return []string{pubLine(t)}, nil }
	s.Invite(ctx, owner, "github:joe", model.RoleUser, 0)
	if err := s.Revoke(admin, "joe"); err != nil {
		t.Fatal(err)
	}
	if len(acc.disabled) != 1 || acc.disabled[0] != "joe" {
		t.Fatalf("disabled: %v", acc.disabled)
	}
	if _, ok := s.Lookup("joe"); ok {
		t.Fatal("revoked member still found")
	}
	if err := s.Revoke(admin, "joe"); err == nil {
		t.Fatal("second revoke should fail")
	}
}

func TestSweepAndLookupExpired(t *testing.T) {
	s, acc, _, now := setup(t)
	s.Fetch = func(context.Context, string) ([]string, error) { return []string{pubLine(t)}, nil }
	s.Invite(ctx, owner, "github:temp", model.RoleUser, time.Hour)
	s.Invite(ctx, owner, "github:perm", model.RoleUser, 0)
	if _, ok := s.Lookup("temp"); !ok {
		t.Fatal("temp should be active")
	}
	*now = now.Add(2 * time.Hour)
	if _, ok := s.Lookup("temp"); ok {
		t.Fatal("expired member must have no role")
	}
	if _, ok := s.Lookup("perm"); !ok {
		t.Fatal("perm should remain")
	}
	if gone := s.Sweep(); len(gone) != 1 || gone[0] != "temp" {
		t.Fatalf("sweep: %v", gone)
	}
	if len(acc.disabled) != 1 || acc.disabled[0] != "temp" {
		t.Fatalf("disabled: %v", acc.disabled)
	}
	l, _ := s.List()
	if len(l) != 1 || l[0].Name != "perm" {
		t.Fatalf("list: %+v", l)
	}
}

func TestNameCollisionAndReserved(t *testing.T) {
	s, acc, _, _ := setup(t)
	acc.existing["bob"] = true
	res, _ := s.Invite(ctx, owner, "bob@example.com", model.RoleUser, 0)
	a, err := s.Accept(ctx, res.Code, []byte(pubLine(t)), "")
	if err != nil || a.User != "bob2" {
		t.Fatalf("collision: %v %+v", err, a)
	}
	s.Fetch = func(context.Context, string) ([]string, error) { return []string{pubLine(t)}, nil }
	r, err := s.Invite(ctx, owner, "github:root", model.RoleUser, 0)
	if err != nil || r.Member.Name == "root" || !nameRe.MatchString(r.Member.Name) {
		t.Fatalf("reserved: %v %+v", err, r)
	}
	r2, err := s.Invite(ctx, owner, "github:Joe.Smith", model.RoleUser, 0)
	if err == nil {
		t.Fatalf("dot is not a valid GitHub name: %+v", r2)
	}
	r3, err := s.Invite(ctx, owner, "github:9lives", model.RoleUser, 0)
	if err != nil || r3.Member.Name != "u9lives" {
		t.Fatalf("leading digit: %v %+v", err, r3)
	}
}

func TestInviteBadInput(t *testing.T) {
	s, _, _, _ := setup(t)
	for _, who := range []string{"", "plain", "github:-bad", "a b@c.com", "x@y"} {
		if _, err := s.Invite(ctx, owner, who, model.RoleUser, 0); err == nil {
			t.Errorf("%q accepted", who)
		}
	}
	if _, err := s.Accept(ctx, "x", []byte("not a key"), ""); err == nil {
		t.Error("bad key accepted")
	}
}

func TestParseFor(t *testing.T) {
	ok := map[string]time.Duration{"": 0, "7d": 7 * 24 * time.Hour, "12h": 12 * time.Hour, "90m": 90 * time.Minute}
	for in, want := range ok {
		got, err := ParseFor(in)
		if err != nil || got != want {
			t.Errorf("ParseFor(%q) = %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"7", "d", "0d", "-1d", "7w", "1.5h", "99999d", "7d "} {
		if _, err := ParseFor(in); err == nil {
			t.Errorf("ParseFor(%q) should fail", in)
		}
	}
}

func TestGithubInviteFetchError(t *testing.T) {
	s, acc, _, _ := setup(t)
	s.Fetch = func(context.Context, string) ([]string, error) { return nil, fmt.Errorf("404") }
	if _, err := s.Invite(ctx, owner, "github:nobody", model.RoleUser, 0); err == nil {
		t.Fatal("want error")
	}
	if len(acc.ensured) != 0 {
		t.Fatal("account created despite failure")
	}
}

// fakeGitHubID gives every login a stable fake numeric id (never the login itself).
func fakeGitHubID(_ context.Context, login string) (string, error) {
	return fmt.Sprint(1000 + len(login)*7 + int(login[0])), nil
}
