package sso

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/auditlog"
	"aspis/internal/ca"
	"aspis/internal/members"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/secrets"
	"aspis/internal/svc"
)

const (
	devCode   = "DEVICECODE-very-secret-123"
	cliSecret = "CLIENTSECRET-very-secret-456"
	token     = "ACCESSTOKEN-789"
)

// ---- fakes ----

type memSecrets struct {
	mu sync.Mutex
	m  map[string]string
}

func (s *memSecrets) Get(n string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.m[n]
	if !ok {
		return "", secrets.ErrNotFound
	}
	return v, nil
}
func (s *memSecrets) Set(n, v string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[n] = v
	return nil
}
func (s *memSecrets) Delete(n string) error         { delete(s.m, n); return nil }
func (s *memSecrets) List() ([]secrets.Info, error) { return nil, nil }

type fakeAcc struct {
	ensured  map[string][]string
	admin    map[string]bool
	disabled []string
}

func (f *fakeAcc) Exists(n string) bool { _, ok := f.ensured[n]; return ok }
func (f *fakeAcc) Ensure(n string, k []string, a bool) error {
	f.ensured[n] = k
	f.admin[n] = a
	return nil
}
func (f *fakeAcc) Disable(n string) error { f.disabled = append(f.disabled, n); return nil }

type fakeShield struct{ fails []string }

func (f *fakeShield) RecordFailure(ip, _ string) { f.fails = append(f.fails, ip) }
func (f *fakeShield) Blocked(string) bool        { return false }

type fakeAlerts struct{ got []model.Alert }

func (f *fakeAlerts) Emit(_ context.Context, a model.Alert) error {
	f.got = append(f.got, a)
	return nil
}

// fakeProv is a provider whose answers the test scripts.
type fakeProv struct {
	polls     []error // consumed one per Poll; empty means success
	pollCount int
	id        *Identity
	orgs      map[string]bool
	orgCalls  int
	needOrg   bool
	startErr  error
	expiresIn int
}

func (f *fakeProv) Start(_ context.Context, _ string, needOrg bool) (*Device, error) {
	f.needOrg = needOrg
	if f.startErr != nil {
		return nil, f.startErr
	}
	exp := f.expiresIn
	if exp == 0 {
		exp = 900
	}
	return &Device{DeviceCode: devCode, UserCode: "ABCD-1234", VerificationURI: "https://example.test/device", Interval: 5, ExpiresIn: exp}, nil
}
func (f *fakeProv) Poll(_ context.Context, _, secret, code string) (string, error) {
	f.pollCount++
	if secret != cliSecret || code != devCode {
		return "", errors.New("wrong credentials passed to provider")
	}
	if len(f.polls) > 0 {
		e := f.polls[0]
		f.polls = f.polls[1:]
		return "", e
	}
	return token, nil
}
func (f *fakeProv) Identity(context.Context, string) (*Identity, error) { return f.id, nil }
func (f *fakeProv) InOrg(_ context.Context, _, _, org, team string) (bool, error) {
	f.orgCalls++
	k := org
	if team != "" {
		k += "/" + team
	}
	return f.orgs[k], nil
}

type env struct {
	s      *Service
	d      *svc.Deps
	ms     *members.Service
	acc    *fakeAcc
	sh     *fakeShield
	al     *fakeAlerts
	logBuf *bytes.Buffer
	gh, gg *fakeProv
	now    *time.Time
	ca     *ca.CA
	pub    string
}

var (
	ctx      = context.Background()
	ownerC   = rpc.Caller{Username: "root", Owner: true, Role: model.RoleAdmin}
	adminC   = rpc.Caller{Username: "ann", Role: model.RoleAdmin}
	userC    = rpc.Caller{Username: "bob", Role: model.RoleUser}
	stranger = rpc.Caller{Username: "nobody"}
)

func newEnv(t *testing.T) *env {
	t.Helper()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	e := &env{now: &now, acc: &fakeAcc{ensured: map[string][]string{}, admin: map[string]bool{}}, sh: &fakeShield{}, al: &fakeAlerts{}, logBuf: &bytes.Buffer{}}
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(priv)
	e.ca = ca.New(signer)
	e.ca.Now = func() time.Time { return now }
	e.d = &svc.Deps{
		StateDir: t.TempDir(), ServerName: "box", Log: auditlog.New(e.logBuf), RPC: rpc.NewServer(),
		Secrets: &memSecrets{m: map[string]string{}}, Now: func() time.Time { return now },
		Alerts: e.al, Shield: e.sh, CA: e.ca, HostKey: func() string { return "ssh-ed25519 HOSTKEY" },
	}
	e.ms = members.NewService(e.d, filepath.Join(e.d.StateDir, "members.json"), e.acc, nil)
	e.d.Directory = e.ms
	e.s = NewService(e.d, e.d.Path("sso.json"))
	e.gh, e.gg = &fakeProv{}, &fakeProv{}
	e.s.Providers = map[string]Provider{"github": e.gh, "google": e.gg}
	e.s.ResolveUser = fakeResolve
	e.s.Register()
	e.pub = pubLine(t)
	return e
}

func (e *env) configure(t *testing.T, provider string) {
	t.Helper()
	if err := e.s.Configure(ownerC, configureReq{Provider: provider, ClientID: "client-" + provider, ClientSecret: cliSecret}); err != nil {
		t.Fatal(err)
	}
}

func (e *env) allow(t *testing.T, rule, role string) {
	t.Helper()
	if err := e.s.AddRule(ownerC, rule, role); err != nil {
		t.Fatal(err)
	}
}

func pubLine(t *testing.T) string {
	t.Helper()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	k, _ := ssh.NewPublicKey(pub)
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

func (e *env) start(t *testing.T, provider, ip string) StartResult {
	t.Helper()
	r, err := e.s.Start(ctx, ip, provider)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return r.(StartResult)
}

// poll waits one interval, then polls.
func (e *env) poll(handle string) (any, error) {
	*e.now = e.now.Add(6 * time.Second)
	return e.s.Poll(ctx, "1.2.3.4", handle, e.pub)
}

// ---- tests ----
