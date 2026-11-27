package sso

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/auditlog"
	"aspis/internal/model"
	"aspis/internal/rpc"
)

func ghID(login string) *Identity {
	login = strings.ToLower(login) // the real provider lowercases
	return &Identity{ID: "github:" + ghNum(login), Login: login, NameHint: login}
}

// ghNum is the fake numeric GitHub id of a login.
func ghNum(login string) string {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(login)))
	return fmt.Sprint(h.Sum32())
}

func fakeResolve(_ context.Context, login string) (string, error) { return ghNum(login), nil }

func ggID(email, hd string, verified bool) *Identity {
	return &Identity{ID: "google:" + email, Login: email, NameHint: strings.SplitN(email, "@", 2)[0], Domain: hd, Verified: verified}
}

// login runs a whole sign-in to the end.
func (e *env) login(t *testing.T, provider string) (any, error) {
	t.Helper()
	h := e.start(t, provider, "1.2.3.4")
	return e.poll(h.Handle)
}

func isForbidden(err error) bool {
	var re *rpc.Error
	return errors.As(err, &re) && re.Code == rpc.CodeForbidden
}

func TestParseRule(t *testing.T) {
	good := map[string]struct {
		kind model.AllowKind
		val  string
	}{
		"github:Alice":          {model.AllowGitHubUser, "alice"},
		"github-org:Acme":       {model.AllowGitHubOrg, "acme"},
		"github-org:acme/ops-1": {model.AllowGitHubOrg, "acme/ops-1"},
		"google:@Example.COM":   {model.AllowGoogleDomain, "example.com"},
	}
	for in, w := range good {
		k, v, err := ParseRule(in)
		if err != nil || k != w.kind || v != w.val {
			t.Errorf("%q: %v %q %v", in, k, v, err)
		}
	}
	for _, in := range []string{
		"", "alice", "github:", "github:-bad", "github:a b", "github:a/b", "github:" + strings.Repeat("a", 40),
		"github-org:", "github-org:acme/", "github-org:acme/a/b", "github-org:a;b", "github-org:acme/..",
		"google:example.com", "google:@", "google:@nodot", "google:@a..com", "google:@exa mple.com", "google:@-a.com",
		"gitlab:alice", "github:alice\nmore",
	} {
		if _, _, err := ParseRule(in); err == nil {
			t.Errorf("%q was accepted", in)
		}
	}
}

func TestDefaultDeny(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.gh.id = ghID("mallory")
	e.allow(t, "github:alice", "user") // someone else
	_, err := e.login(t, "github")
	if !isForbidden(err) {
		t.Fatalf("want forbidden, got %v", err)
	}
	if len(e.acc.ensured) != 0 {
		t.Fatal("an account was created for a denied person")
	}
	if len(e.sh.fails) != 1 || e.sh.fails[0] != "1.2.3.4" {
		t.Fatalf("shield not told: %v", e.sh.fails)
	}
	if !strings.Contains(e.logBuf.String(), `"type":"`+auditlog.TypeLoginFailed+`"`) {
		t.Fatalf("no login_failed event: %s", e.logBuf.String())
	}
	// With an empty allow list everyone is denied too.
	e2 := newEnv(t)
	e2.configure(t, "github")
	e2.gh.id = ghID("alice")
	if _, err := e2.login(t, "github"); !isForbidden(err) {
		t.Fatalf("empty list: %v", err)
	}
}

func TestDeniedHandleIsDead(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.gh.id = ghID("mallory")
	h := e.start(t, "github", "1.2.3.4")
	if _, err := e.poll(h.Handle); !isForbidden(err) {
		t.Fatal(err)
	}
	e.allow(t, "github:mallory", "user") // even if allowed later, the old handle stays dead
	if _, err := e.poll(h.Handle); !isForbidden(err) {
		t.Fatalf("handle reused: %v", err)
	}
	if e.gh.pollCount != 1 {
		t.Fatalf("provider polled %d times", e.gh.pollCount)
	}
}

func TestGitHubUserRule(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:Alice", "user")
	e.gh.id = ghID("alice")
	r, err := e.login(t, "github")
	if err != nil {
		t.Fatal(err)
	}
	d := r.(Done)
	if d.Status != "ok" || d.User != "alice" || d.Role != model.RoleUser || d.Server != "box" || d.HostKey == "" {
		t.Fatalf("%+v", d)
	}
	if keys, ok := e.acc.ensured["alice"]; !ok || len(keys) != 0 || e.acc.admin["alice"] {
		t.Fatalf("account: %v %v", e.acc.ensured, e.acc.admin)
	}
	m, ok := e.ms.Lookup("alice")
	if !ok || m.Method != "sso:github" || m.Identity != "github:"+ghNum("alice") || m.LastLogin == nil {
		t.Fatalf("member: %+v", m)
	}
	var kinds []string
	for _, a := range e.al.got {
		kinds = append(kinds, string(a.Kind))
	}
	if strings.Join(kinds, ",") != string(model.AlertMemberEnrolled) {
		t.Fatalf("alerts: %v", kinds)
	}
	if !strings.Contains(e.logBuf.String(), `"type":"login"`) {
		t.Fatal("no login event")
	}
	// A second login finds the same member and does not alert again.
	if r, err = e.login(t, "github"); err != nil || r.(Done).User != "alice" {
		t.Fatalf("%v %v", r, err)
	}
	if len(e.al.got) != 1 || len(e.acc.ensured) != 1 {
		t.Fatalf("second login created things: %v %v", e.al.got, e.acc.ensured)
	}
	// Another person is still refused.
	e.gh.id = ghID("bob")
	if _, err := e.login(t, "github"); !isForbidden(err) {
		t.Fatal(err)
	}
}

func TestGitHubOrgAndTeam(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github-org:acme", "user")
	e.allow(t, "github-org:acme/ops", "admin")
	e.gh.id = ghID("carol")

	// Not in the org: refused.
	if _, err := e.login(t, "github"); !isForbidden(err) {
		t.Fatal(err)
	}
	if !e.gh.needOrg {
		t.Fatal("read:org scope not asked for although an org rule exists")
	}
	// Org member only: user.
	e.gh.orgs = map[string]bool{"acme": true}
	r, err := e.login(t, "github")
	if err != nil || r.(Done).Role != model.RoleUser {
		t.Fatalf("%v %v", r, err)
	}
	// Team member too: the highest role wins, but an existing member keeps their role.
	e.gh.id = ghID("dave")
	e.gh.orgs = map[string]bool{"acme": true, "acme/ops": true}
	r, err = e.login(t, "github")
	if err != nil || r.(Done).Role != model.RoleAdmin || !e.acc.admin["dave"] {
		t.Fatalf("%v %v", r, err)
	}
	if len(e.al.got) != 4 { // admin rule, carol enrolled, dave enrolled, dave admin
		t.Fatalf("alerts: %+v", e.al.got)
	}
}

func TestNoOrgScopeWithoutOrgRule(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.start(t, "github", "1.2.3.4")
	if e.gh.needOrg {
		t.Fatal("asked for read:org without an org rule")
	}
	e.gh.id = ghID("alice")
	if _, err := e.login(t, "github"); err != nil || e.gh.orgCalls != 0 {
		t.Fatalf("%v, org calls %d", err, e.gh.orgCalls)
	}
}

func TestGoogleDomain(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "google")
	e.allow(t, "google:@example.com", "user")

	e.gg.id = ggID("zed@example.com", "example.com", true)
	r, err := e.login(t, "google")
	if err != nil {
		t.Fatal(err)
	}
	if d := r.(Done); d.User != "zed" {
		t.Fatalf("%+v", d)
	}
	if m, _ := e.ms.Lookup("zed"); m == nil || m.Method != "sso:google" || m.Identity != "google:zed@example.com" {
		t.Fatalf("member %+v", m)
	}
	for name, id := range map[string]*Identity{
		"unverified email": ggID("eve@example.com", "example.com", false),
		"other domain":     ggID("eve@evil.com", "evil.com", true),
		"personal account": ggID("eve@example.com", "", true), // no hd claim
		"hd differs":       ggID("eve@example.com", "evil.com", true),
		"lookalike suffix": ggID("eve@notexample.com", "notexample.com", true),
		"github rule only": ggID("eve@other.org", "other.org", true),
	} {
		e.gg.id = id
		if _, err := e.login(t, "google"); !isForbidden(err) {
			t.Errorf("%s: want forbidden, got %v", name, err)
		}
	}
	// A GitHub rule never matches a Google identity and vice versa.
	e.allow(t, "github:eve", "user")
	e.gg.id = ggID("eve@other.org", "other.org", true)
	if _, err := e.login(t, "google"); !isForbidden(err) {
		t.Fatal("github rule matched a google identity")
	}
}

func TestAdminViaAllowOnlyByOwner(t *testing.T) {
	e := newEnv(t)
	if err := e.s.AddRule(adminC, "github:alice", "admin"); !isForbidden(err) {
		t.Fatalf("admin made an admin rule: %v", err)
	}
	if err := e.s.AddRule(adminC, "github:alice", "user"); err != nil {
		t.Fatal(err)
	}
	// An admin cannot upgrade, change or remove an admin rule.
	if err := e.s.AddRule(ownerC, "github:bob", "admin"); err != nil {
		t.Fatal(err)
	}
	if err := e.s.AddRule(adminC, "github:bob", "user"); !isForbidden(err) {
		t.Fatalf("admin downgraded an admin rule: %v", err)
	}
	if err := e.s.RemoveRule(adminC, "github:bob"); !isForbidden(err) {
		t.Fatalf("admin removed an admin rule: %v", err)
	}
	if err := e.s.AddRule(ownerC, "github:alice", "root"); err == nil {
		t.Fatal("bad role accepted")
	}
	// The sign-in of an allowed admin makes an admin account.
	e.configure(t, "github")
	e.gh.id = ghID("bob")
	r, err := e.login(t, "github")
	if err != nil || r.(Done).Role != model.RoleAdmin || !e.acc.admin["bob"] {
		t.Fatalf("%v %v", r, err)
	}
	kinds := ""
	for _, a := range e.al.got {
		kinds += string(a.Kind) + ","
	}
	if kinds != "role_admin,member_enrolled,role_admin," {
		t.Fatalf("alerts: %s", kinds)
	}
	// Owner can remove it; then a new person is denied.
	if err := e.s.RemoveRule(ownerC, "github:bob"); err != nil {
		t.Fatal(err)
	}
	if err := e.s.RemoveRule(ownerC, "github:bob"); err == nil {
		t.Fatal("removing a missing rule succeeded")
	}
	l, _ := e.s.Rules()
	if len(l) != 1 || l[0].Value != "alice" {
		t.Fatalf("%+v", l)
	}
}

func TestHandleExpiry(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.gh.id = ghID("alice")
	e.gh.expiresIn = 3600 // provider says an hour; we cap at 15 minutes
	h := e.start(t, "github", "1.2.3.4")
	if h.ExpiresIn != 900 {
		t.Fatalf("expires_in %d", h.ExpiresIn)
	}
	*e.now = e.now.Add(16 * time.Minute)
	if _, err := e.s.Poll(ctx, "1.2.3.4", h.Handle, e.pub); !isForbidden(err) {
		t.Fatalf("expired handle accepted: %v", err)
	}
	if e.gh.pollCount != 0 {
		t.Fatal("provider polled for an expired handle")
	}
	// A short provider lifetime is respected.
	e.gh.expiresIn = 60
	h = e.start(t, "github", "1.2.3.4")
	*e.now = e.now.Add(2 * time.Minute)
	if _, err := e.s.Poll(ctx, "1.2.3.4", h.Handle, e.pub); !isForbidden(err) {
		t.Fatalf("short-lived handle accepted: %v", err)
	}
}

func TestHandleSingleUse(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.gh.id = ghID("alice")
	h := e.start(t, "github", "1.2.3.4")
	if _, err := e.poll(h.Handle); err != nil {
		t.Fatal(err)
	}
	if _, err := e.poll(h.Handle); !isForbidden(err) {
		t.Fatalf("second use: %v", err)
	}
	if _, err := e.poll("00000000000000000000000000000000"); !isForbidden(err) {
		t.Fatalf("made-up handle: %v", err)
	}
	if len(e.sh.fails) != 2 {
		t.Fatalf("shield should hear about both bad handles: %v", e.sh.fails)
	}
}

func TestPendingCaps(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	for i := 0; i < maxPendingPerIP; i++ {
		e.start(t, "github", "9.9.9.9")
	}
	if _, err := e.s.Start(ctx, "9.9.9.9", "github"); !isForbidden(err) {
		t.Fatalf("per-IP cap: %v", err)
	}
	// Other addresses fill the global cap.
	for i := maxPendingPerIP; i < maxPending; i++ {
		e.start(t, "github", "10.0.0."+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	if _, err := e.s.Start(ctx, "8.8.8.8", "github"); !isForbidden(err) {
		t.Fatalf("global cap: %v", err)
	}
	// Expired ones free the slots.
	*e.now = e.now.Add(16 * time.Minute)
	e.start(t, "github", "8.8.8.8")
}

func TestStartRefusedWhenNotConfigured(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"github", "google", "gitlab", ""} {
		if _, err := e.s.Start(ctx, "1.2.3.4", p); !isForbidden(err) {
			t.Errorf("%q: %v", p, err)
		}
	}
	// A client ID alone is not enough: the secret must be stored too.
	e.configure(t, "github")
	e.d.Secrets.Delete(secretName("github"))
	if _, err := e.s.Start(ctx, "1.2.3.4", "github"); !isForbidden(err) {
		t.Fatalf("no secret: %v", err)
	}
}

func TestSlowDownAndInterval(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.gh.id = ghID("alice")
	e.gh.polls = []error{ErrPending, ErrSlowDown}
	h := e.start(t, "github", "1.2.3.4")
	pending := func(r any, err error) {
		t.Helper()
		if err != nil || r.(map[string]string)["status"] != "pending" {
			t.Fatalf("want pending, got %v %v", r, err)
		}
	}
	// Too early: the provider is not asked at all.
	pending(e.s.Poll(ctx, "1.2.3.4", h.Handle, e.pub))
	if e.gh.pollCount != 0 {
		t.Fatal("asked the provider before the interval passed")
	}
	*e.now = e.now.Add(5 * time.Second)
	pending(e.s.Poll(ctx, "1.2.3.4", h.Handle, e.pub)) // authorization_pending
	*e.now = e.now.Add(5 * time.Second)
	pending(e.s.Poll(ctx, "1.2.3.4", h.Handle, e.pub)) // slow_down: interval becomes 10s
	*e.now = e.now.Add(6 * time.Second)
	pending(e.s.Poll(ctx, "1.2.3.4", h.Handle, e.pub))
	if e.gh.pollCount != 2 {
		t.Fatalf("polled %d times, want 2", e.gh.pollCount)
	}
	*e.now = e.now.Add(5 * time.Second) // 11s after slow_down
	r, err := e.s.Poll(ctx, "1.2.3.4", h.Handle, e.pub)
	if err != nil || r.(Done).Status != "ok" {
		t.Fatalf("%v %v", r, err)
	}
}

func TestProviderDeniedOrExpired(t *testing.T) {
	for _, pe := range []error{ErrDenied, ErrExpired} {
		e := newEnv(t)
		e.configure(t, "github")
		e.gh.polls = []error{pe}
		h := e.start(t, "github", "1.2.3.4")
		if _, err := e.poll(h.Handle); !isForbidden(err) {
			t.Fatalf("%v: %v", pe, err)
		}
		if _, err := e.poll(h.Handle); !isForbidden(err) || e.gh.pollCount != 1 {
			t.Fatalf("handle survived %v", pe)
		}
	}
}

func TestPubkeyMustBePlainKey(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.gh.id = ghID("alice")
	h := e.start(t, "github", "1.2.3.4")
	*e.now = e.now.Add(6 * time.Second)
	for _, bad := range []string{"", "junk", e.pub + "\nssh-ed25519 AAAA"} {
		if _, err := e.s.Poll(ctx, "1.2.3.4", h.Handle, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	// A certificate is not a plain key.
	pub, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(e.pub))
	cert, _ := e.ca.Sign(pub, caSpec("x"))
	if _, err := e.s.Poll(ctx, "1.2.3.4", h.Handle, string(ssh.MarshalAuthorizedKey(cert))); err == nil {
		t.Fatal("certificate accepted")
	}
	// The handle was not spent by the bad attempts.
	if r, err := e.s.Poll(ctx, "1.2.3.4", h.Handle, e.pub); err != nil || r.(Done).Status != "ok" {
		t.Fatalf("%v %v", r, err)
	}
}

func TestCertShape(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.gh.id = ghID("Alice")
	r, err := e.login(t, "github")
	if err != nil {
		t.Fatal(err)
	}
	d := r.(Done)
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(d.Cert))
	if err != nil {
		t.Fatal(err)
	}
	cert, ok := pub.(*ssh.Certificate)
	if !ok {
		t.Fatal("not a certificate")
	}
	if len(cert.ValidPrincipals) != 1 || cert.ValidPrincipals[0] != "alice" || d.User != "alice" {
		t.Fatalf("principals %v", cert.ValidPrincipals)
	}
	if cert.KeyId != "sso:github:"+ghNum("alice") {
		t.Fatalf("key id %q", cert.KeyId)
	}
	ttl := time.Duration(cert.ValidBefore-cert.ValidAfter) * time.Second
	if ttl != 12*time.Hour+time.Minute { // 12h plus the 1 minute clock-skew allowance
		t.Fatalf("ttl %v", ttl)
	}
	if want := e.now.Add(12 * time.Hour).UTC().Format(time.RFC3339); d.Expires != want {
		t.Fatalf("expires %s want %s", d.Expires, want)
	}
	if _, ok := cert.Permissions.Extensions["permit-pty"]; !ok {
		t.Fatal("no pty")
	}
	for _, x := range []string{"permit-port-forwarding", "permit-agent-forwarding", "permit-X11-forwarding", "permit-user-rc"} {
		if _, ok := cert.Permissions.Extensions[x]; ok {
			t.Errorf("%s granted", x)
		}
	}
	if len(cert.CriticalOptions) != 0 {
		t.Fatalf("critical options %v", cert.CriticalOptions)
	}
	if err := e.ca.Check(cert, "alice", *e.now); err != nil {
		t.Fatal(err)
	}
	if e.ca.Check(cert, "root", *e.now) == nil {
		t.Fatal("cert valid for another user")
	}
	if e.ca.Check(cert, "alice", e.now.Add(13*time.Hour)) == nil {
		t.Fatal("cert still valid after 13h")
	}
	if string(cert.Key.Marshal()) != e.pubMarshal(t) {
		t.Fatal("cert is for a different key")
	}
}

func TestExpiredMemberNotRevived(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.gh.id = ghID("alice")
	if _, err := e.login(t, "github"); err != nil {
		t.Fatal(err)
	}
	// Give the member a grant that ends in 1 hour: the cert is cut short.
	setExpiry(t, e, "alice", e.now.Add(time.Hour))
	r, err := e.login(t, "github")
	if err != nil {
		t.Fatal(err)
	}
	pub, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(r.(Done).Cert))
	if c := pub.(*ssh.Certificate); c.ValidBefore > uint64(e.now.Add(time.Hour).Unix()) {
		t.Fatal("cert outlives the member's grant")
	}
	// After the grant ended (and before the sweep removed them) sign-in is refused.
	*e.now = e.now.Add(2 * time.Hour)
	if _, err := e.login(t, "github"); !isForbidden(err) {
		t.Fatalf("expired member signed in: %v", err)
	}
}

func TestRevokedPersonReEntersOnlyIfStillAllowed(t *testing.T) {
	e := newEnv(t)
	e.configure(t, "github")
	e.allow(t, "github:alice", "user")
	e.gh.id = ghID("alice")
	if _, err := e.login(t, "github"); err != nil {
		t.Fatal(err)
	}
	if err := e.ms.Revoke(ownerC, "alice"); err != nil {
		t.Fatal(err)
	}
	if err := e.s.RemoveRule(ownerC, "github:alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.login(t, "github"); !isForbidden(err) {
		t.Fatalf("revoked and no longer allowed: %v", err)
	}
	if _, ok := e.ms.Lookup("alice"); ok {
		t.Fatal("revoked member came back")
	}
}

func TestSecretsNeverLeak(t *testing.T) {
	e := newEnv(t)
	var all []string
	note := func(v any, err error) {
		if v != nil {
			b, _ := json.Marshal(v)
			all = append(all, string(b))
		}
		if err != nil {
			all = append(all, err.Error())
			var re *rpc.Error
			if errors.As(err, &re) {
				b, _ := json.Marshal(re)
				all = append(all, string(b))
			}
		}
	}
	// configure, status and list through the RPC server
	call := func(c rpc.Caller, method string, params any) {
		b, _ := json.Marshal(params)
		resp := e.d.RPC.Handle(ctx, c, rpc.Request{Method: method, Params: b})
		rb, _ := json.Marshal(resp)
		all = append(all, string(rb))
	}
	call(ownerC, "sso.configure", map[string]string{"provider": "github", "client_id": "cid", "client_secret": cliSecret})
	call(ownerC, "sso.configure", map[string]string{"provider": "google", "client_id": "cid", "client_secret": cliSecret})
	call(ownerC, "sso.status", nil)
	call(ownerC, "allow.add", map[string]string{"rule": "github:alice"})
	call(ownerC, "allow.list", nil)
	e.gh.id = ghID("alice")
	e.gg.id = ggID("zed@example.com", "", false)
	// full flows: pending, ok, denied, failing provider
	e.gh.polls = []error{ErrPending, ErrSlowDown}
	h := e.start(t, "github", "1.2.3.4")
	all = append(all, mustJSON(h))
	for i := 0; i < 4; i++ {
		note(e.poll(h.Handle))
		*e.now = e.now.Add(6 * time.Second)
	}
	e.gh.id = ghID("mallory")
	note(e.login(t, "github"))
	e.gh.polls = []error{ErrDenied}
	note(e.login(t, "github"))
	e.gh.polls = []error{errors.New("boom")}
	note(e.login(t, "github"))
	note(e.s.Poll(ctx, "1.2.3.4", "nope", e.pub))
	note(e.login(t, "google"))
	note(e.s.Start(ctx, "1.2.3.4", "google"))

	all = append(all, e.logBuf.String())
	for _, a := range e.al.got {
		all = append(all, mustJSON(a))
	}
	text := strings.Join(all, "\n")
	for _, secret := range []string{devCode, cliSecret, token} {
		if strings.Contains(text, secret) {
			t.Fatalf("%q leaked:\n%s", secret, text)
		}
	}
	if !strings.Contains(e.logBuf.String(), `"setting":"sso"`) {
		t.Fatal("configure was not audited")
	}
	st, _ := e.d.Secrets.Get(secretName("github"))
	if st != cliSecret {
		t.Fatal("secret not stored in the secret store")
	}
	raw := mustReadFile(t, e.d.Path("sso.json"))
	if strings.Contains(raw, cliSecret) || !strings.Contains(raw, `"client_id": "cid"`) {
		t.Fatalf("sso.json: %s", raw)
	}
}

func TestConfiguredStatus(t *testing.T) {
	e := newEnv(t)
	status := func() map[string]bool {
		resp := e.d.RPC.Handle(ctx, ownerC, rpc.Request{Method: "sso.status"})
		if resp.Error != nil {
			t.Fatal(resp.Error)
		}
		var out struct {
			Providers []struct {
				Provider   string `json:"provider"`
				Configured bool   `json:"configured"`
			} `json:"providers"`
		}
		if err := json.Unmarshal(resp.Result, &out); err != nil {
			t.Fatal(err)
		}
		m := map[string]bool{}
		for _, p := range out.Providers {
			m[p.Provider] = p.Configured
		}
		return m
	}
	if s := status(); len(s) != 2 || s["github"] || s["google"] {
		t.Fatalf("%v", s)
	}
	e.configure(t, "google")
	if s := status(); s["github"] || !s["google"] {
		t.Fatalf("%v", s)
	}
	for _, bad := range []configureReq{
		{"gitlab", "id", "s"}, {"github", "", "s"}, {"github", "id with space", "s"}, {"github", "id", ""},
		{"github", "id", "a\nb"}, {"github", "id", strings.Repeat("x", 600)},
	} {
		if err := e.s.Configure(ownerC, bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestRPCPermissions(t *testing.T) {
	e := newEnv(t)
	for _, m := range []struct {
		name   string
		params any
	}{
		{"sso.configure", map[string]string{"provider": "github", "client_id": "x", "client_secret": "y"}},
		{"sso.status", nil},
		{"allow.add", map[string]string{"rule": "github:alice"}},
		{"allow.remove", map[string]string{"rule": "github:alice"}},
		{"allow.list", nil},
	} {
		b, _ := json.Marshal(m.params)
		for _, c := range []rpc.Caller{userC, stranger} {
			resp := e.d.RPC.Handle(ctx, c, rpc.Request{Method: m.name, Params: b})
			if resp.Error == nil || resp.Error.Code != rpc.CodeForbidden {
				t.Errorf("%s by %s: %+v", m.name, c.Username, resp.Error)
			}
		}
		if resp := e.d.RPC.Handle(ctx, adminC, rpc.Request{Method: m.name, Params: b}); resp.Error != nil && resp.Error.Code == rpc.CodeForbidden {
			t.Errorf("admin refused %s: %v", m.name, resp.Error)
		}
	}
	// An admin may add a user rule over RPC but not an admin rule.
	b, _ := json.Marshal(map[string]string{"rule": "github:zed", "role": "admin"})
	if resp := e.d.RPC.Handle(ctx, adminC, rpc.Request{Method: "allow.add", Params: b}); resp.Error == nil || resp.Error.Code != rpc.CodeForbidden {
		t.Fatalf("%+v", resp.Error)
	}
	// The enrollment kinds are registered.
	for _, k := range []string{"login.start", "login.poll"} {
		if _, ok, _ := e.d.Enroll(ctx, svcReq(k, `{}`)); !ok {
			t.Errorf("%s not registered", k)
		}
	}
}
