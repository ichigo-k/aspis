package share

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/ca"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/svc"
)

type fakeSessions struct {
	live   map[string]bool
	guests []string
	kicked []string
	open   []bool
}

func (f *fakeSessions) List(string) ([]model.SessionInfo, error) { return nil, nil }
func (f *fakeSessions) Exists(o, s string) bool                  { return f.live[o+"/"+s] }
func (f *fakeSessions) AttachGuest(context.Context, svc.GuestAttach, io.ReadWriter) error {
	return nil
}
func (f *fakeSessions) KickGuest(o, s, g string) error { f.kicked = append(f.kicked, g); return nil }
func (f *fakeSessions) SetGuestsOpen(o, s string, open bool) error {
	f.open = append(f.open, open)
	return nil
}
func (f *fakeSessions) Guests(o, s string) []string { return f.guests }

type fakeShield struct{ fails []string }

func (f *fakeShield) RecordFailure(ip, r string) { f.fails = append(f.fails, ip) }
func (f *fakeShield) Blocked(string) bool        { return false }

func setup(t *testing.T) (*Service, *fakeSessions, *fakeShield, *time.Time) {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	fs := &fakeSessions{live: map[string]bool{"alice/work": true}}
	sh := &fakeShield{}
	a := ca.New(signer)
	a.Now = func() time.Time { return now }
	d := &svc.Deps{StateDir: t.TempDir(), Sessions: fs, Shield: sh, CA: a, Now: func() time.Time { return now }}
	return &Service{D: d, Path: filepath.Join(d.StateDir, "invites.json")}, fs, sh, &now
}

func guestKey(t *testing.T) []byte {
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	k, _ := ssh.NewPublicKey(pub)
	return ssh.MarshalAuthorizedKey(k)
}

func TestRedeemScopedAndSingleUse(t *testing.T) {
	s, _, _, _ := setup(t)
	code, _, err := s.Create("alice", "work", true, 0)
	if err != nil {
		t.Fatal(err)
	}
	g, err := s.Redeem(code, "bob", guestKey(t), "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	pk, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(g.Cert))
	cert := pk.(*ssh.Certificate)
	if got := cert.CriticalOptions["force-command"]; got != "aspd guest alice work bob ro" {
		t.Fatalf("force-command = %q", got)
	}
	if _, ok := cert.Extensions["permit-port-forwarding"]; ok {
		t.Fatal("forwarding must not be allowed")
	}
	if _, ok := cert.Extensions["permit-agent-forwarding"]; ok {
		t.Fatal("agent forwarding must not be allowed")
	}
	if _, err := s.Redeem(code, "eve", guestKey(t), "5.6.7.8"); err != ErrBadCode {
		t.Fatalf("second use: %v", err)
	}
}

func TestCodeIsHashedAtRest(t *testing.T) {
	s, _, _, _ := setup(t)
	code, _, _ := s.Create("alice", "work", false, 0)
	b, _ := readFile(s.Path)
	if contains(b, code) || contains(b, normalize(code)) {
		t.Fatal("plain code found on disk")
	}
}

func TestExpiryWrongCodeAndFailureCount(t *testing.T) {
	s, _, sh, now := setup(t)
	code, _, _ := s.Create("alice", "work", false, 5*time.Minute)
	if _, err := s.Redeem("AAAA-BBBB-CCCC-DDDD", "bob", guestKey(t), "9.9.9.9"); err != ErrBadCode {
		t.Fatal("wrong code accepted")
	}
	if len(sh.fails) != 1 || sh.fails[0] != "9.9.9.9" {
		t.Fatalf("shield failures = %v", sh.fails)
	}
	*now = now.Add(6 * time.Minute)
	if _, err := s.Redeem(code, "bob", guestKey(t), "1.1.1.1"); err != ErrBadCode {
		t.Fatalf("expired code: %v", err)
	}
}

func TestCreateRules(t *testing.T) {
	s, _, _, _ := setup(t)
	if _, _, err := s.Create("alice", "nope", false, 0); err == nil {
		t.Fatal("shared a session that does not exist")
	}
	if _, _, err := s.Create("bob", "work", false, 0); err == nil {
		t.Fatal("bob shared alice's session")
	}
	if _, _, err := s.Create("alice", "work", false, 48*time.Hour); err == nil {
		t.Fatal("long invite allowed")
	}
}

func TestRedeemRejectsBadInput(t *testing.T) {
	s, _, _, _ := setup(t)
	code, _, _ := s.Create("alice", "work", false, 0)
	if _, err := s.Redeem(code, "bad name;rm", guestKey(t), ""); err == nil {
		t.Fatal("bad guest name accepted")
	}
	if _, err := s.Redeem(code, "bob", []byte("junk"), ""); err == nil {
		t.Fatal("bad key accepted")
	}
	// bad input must not burn the code
	if _, err := s.Redeem(code, "bob", guestKey(t), ""); err != nil {
		t.Fatalf("code burned by bad input: %v", err)
	}
}

func TestUnshareKicksAndCancelsInvites(t *testing.T) {
	s, fs, _, _ := setup(t)
	code, _, _ := s.Create("alice", "work", false, 0)
	fs.guests = []string{"bob", "carol"}
	n, err := s.Unshare("alice", "work")
	if err != nil || n != 2 || len(fs.kicked) != 2 {
		t.Fatalf("n=%d err=%v kicked=%v", n, err, fs.kicked)
	}
	if _, err := s.Redeem(code, "dan", guestKey(t), ""); err != ErrBadCode {
		t.Fatalf("invite survived unshare: %v", err)
	}
	if len(fs.open) == 0 || fs.open[len(fs.open)-1] {
		t.Fatalf("unshare did not close the session to guests: %v", fs.open)
	}
}

// N3: with nobody connected, unshare must still close the session to guests,
// and a new share must open it again.
func TestUnshareClosesWithNoGuestsAndReshareOpens(t *testing.T) {
	s, fs, _, _ := setup(t)
	if _, err := s.Unshare("alice", "work"); err != nil {
		t.Fatal(err)
	}
	if len(fs.open) != 1 || fs.open[0] {
		t.Fatalf("open calls = %v", fs.open)
	}
	if _, _, err := s.Create("alice", "work", false, 0); err != nil {
		t.Fatal(err)
	}
	if len(fs.open) != 2 || !fs.open[1] {
		t.Fatalf("create did not reopen: %v", fs.open)
	}
}

func TestRPCNeedsSessionsPermission(t *testing.T) {
	s, _, _, _ := setup(t)
	s.D.RPC = rpc.NewServer()
	reg(s.D, s)
	resp := s.D.RPC.Handle(context.Background(), rpc.Caller{Username: "x"}, rpc.Request{Method: "share.create", Params: []byte(`{"session":"work"}`)})
	if resp.Error == nil || resp.Error.Code != rpc.CodeForbidden {
		t.Fatalf("no-role caller got %+v", resp)
	}
}
