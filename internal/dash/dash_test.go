package dash

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"aspis/internal/auditlog"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/shield"
	"aspis/internal/svc"
)

type fakeDir struct{ m map[string]*model.Member }

func (f *fakeDir) Lookup(n string) (*model.Member, bool) { m, ok := f.m[n]; return m, ok }
func (f *fakeDir) AdminIPs() []string                    { return nil }

var (
	ownerC = rpc.Caller{Username: "root", Owner: true, Role: model.RoleAdmin}
	adminC = rpc.Caller{Username: "ann", Role: model.RoleAdmin}
	userC  = rpc.Caller{Username: "bob", Role: model.RoleUser}
)

func newTest(t *testing.T) (*Server, *fakeDir, *time.Time) {
	t.Helper()
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	dir := &fakeDir{m: map[string]*model.Member{"ann": {Name: "ann", Role: model.RoleAdmin}}}
	d := &svc.Deps{StateDir: t.TempDir(), ServerName: "box", RPC: rpc.NewServer(), Log: auditlog.New(&bytes.Buffer{}),
		Now: func() time.Time { return now }, Directory: dir}
	sh := shield.New(d.Time)
	d.Shield = sh
	s := New(d, 0)
	s.register()
	return s, dir, &now
}

// client is a browser: it keeps cookies and talks to the handler as localhost.
type client struct {
	t   *testing.T
	ts  *httptest.Server
	hc  *http.Client
	csr string
}

func newClient(t *testing.T, s *Server) *client {
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	return &client{t: t, ts: ts, hc: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *client) get(path string) *http.Response {
	r, err := c.hc.Get(c.ts.URL + path)
	if err != nil {
		c.t.Fatal(err)
	}
	r.Body.Close()
	return r
}

func (c *client) login(token string) {
	if r := c.get("/login?t=" + token); r.StatusCode != http.StatusSeeOther {
		c.t.Fatalf("login = %d", r.StatusCode)
	}
	r, _ := c.hc.Get(c.ts.URL + "/api/me")
	var me struct{ CSRF string }
	json.NewDecoder(r.Body).Decode(&me)
	r.Body.Close()
	c.csr = me.CSRF
}

func (c *client) rpc(method string, csrf bool) (int, rpc.Response) {
	req, _ := http.NewRequest("POST", c.ts.URL+"/api/rpc", strings.NewReader(`{"method":"`+method+`"}`))
	if csrf {
		req.Header.Set("X-Aspis-CSRF", c.csr)
	}
	r, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer r.Body.Close()
	var out rpc.Response
	json.NewDecoder(r.Body).Decode(&out)
	return r.StatusCode, out
}

func TestOnlyAdminsGetALink(t *testing.T) {
	s, _, _ := newTest(t)
	if _, err := s.Open(userC); err == nil {
		t.Fatal("a plain user got a dashboard link")
	}
	if _, err := s.Open(adminC); err != nil {
		t.Fatal(err)
	}
	// Through RPC too: dash.open needs the dashboard permission.
	if r := s.D.RPC.Handle(context.Background(), userC, rpc.Request{Method: "dash.open"}); r.Error == nil {
		t.Fatal("rpc dash.open allowed for a user")
	}
}

func TestTokenWorksOnceAndExpires(t *testing.T) {
	s, _, now := newTest(t)
	c := newClient(t, s)
	tok, _ := s.Open(ownerC)
	c.login(tok)
	c2 := newClient(t, s)
	if r := c2.get("/login?t=" + tok); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("second use = %d", r.StatusCode)
	}
	tok2, _ := s.Open(ownerC)
	*now = now.Add(tokenLife)
	if r := c2.get("/login?t=" + tok2); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expired token = %d", r.StatusCode)
	}
	if r := c2.get("/"); r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("page without a session = %d", r.StatusCode)
	}
}

func TestRPCNeedsSessionAndCSRF(t *testing.T) {
	s, _, _ := newTest(t)
	c := newClient(t, s)
	if code, _ := c.rpc("dash.overview", true); code != http.StatusUnauthorized {
		t.Fatalf("no session = %d", code)
	}
	tok, _ := s.Open(ownerC)
	c.login(tok)
	if code, _ := c.rpc("dash.overview", false); code != http.StatusForbidden {
		t.Fatalf("no CSRF header = %d", code)
	}
	if code, r := c.rpc("dash.overview", true); code != 200 || r.Error != nil {
		t.Fatalf("with CSRF = %d %+v", code, r.Error)
	}
	if code, _ := c.rpc("dash.open", true); code != http.StatusForbidden {
		t.Fatalf("dash.open from the browser = %d", code)
	}
}

func TestForeignOriginAndHostRefused(t *testing.T) {
	s, _, _ := newTest(t)
	c := newClient(t, s)
	tok, _ := s.Open(ownerC)
	c.login(tok)
	req, _ := http.NewRequest("POST", c.ts.URL+"/api/rpc", strings.NewReader(`{"method":"dash.overview"}`))
	req.Header.Set("X-Aspis-CSRF", c.csr)
	req.Header.Set("Origin", "http://evil.example")
	if r, _ := c.hc.Do(req); r.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign origin = %d", r.StatusCode)
	}
	// DNS rebinding: a non-loopback Host name is refused before anything else.
	req, _ = http.NewRequest("GET", c.ts.URL+"/api/me", nil)
	req.Host = "evil.example:7480"
	if r, _ := c.hc.Do(req); r.StatusCode != http.StatusMisdirectedRequest {
		t.Fatalf("foreign Host = %d", r.StatusCode)
	}
}

func TestRevokedAdminLosesDashboardAtOnce(t *testing.T) {
	s, dir, _ := newTest(t)
	c := newClient(t, s)
	tok, _ := s.Open(adminC)
	c.login(tok)
	if code, _ := c.rpc("dash.overview", true); code != 200 {
		t.Fatalf("admin = %d", code)
	}
	dir.m["ann"] = &model.Member{Name: "ann", Role: model.RoleUser} // demoted
	if code, _ := c.rpc("dash.overview", true); code != http.StatusUnauthorized {
		t.Fatalf("demoted admin = %d", code)
	}
}

func TestRefusesNonLoopbackListener(t *testing.T) {
	s, _, _ := newTest(t)
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Skip(err)
	}
	if err := s.ServeListener(context.Background(), ln); err == nil {
		t.Fatal("served on a public address")
	}
}

func TestAdminCannotTouchOwnerSessions(t *testing.T) {
	s, _, _ := newTest(t)
	s.D.Sessions = nil
	if err := s.mayTouch(adminC, "root"); err == nil {
		t.Fatal("admin may touch root's session")
	}
	s.D.Owners = []string{"kephas"}
	if err := s.mayTouch(adminC, "kephas"); err == nil {
		t.Fatal("admin may touch an owner's session")
	}
}

func TestBlockAndUnblock(t *testing.T) {
	s, _, _ := newTest(t)
	do := func(m string, p any) rpc.Response {
		b, _ := json.Marshal(p)
		return s.D.RPC.Handle(context.Background(), ownerC, rpc.Request{Method: m, Params: b})
	}
	if r := do("dash.block", map[string]any{"ip": "127.0.0.1", "minutes": 60}); r.Error == nil {
		t.Fatal("blocked loopback")
	}
	if r := do("dash.block", map[string]any{"ip": "203.0.113.9", "minutes": 60}); r.Error != nil {
		t.Fatal(r.Error)
	}
	if !s.D.Shield.Blocked("203.0.113.9") {
		t.Fatal("not blocked")
	}
	if r := do("dash.unblock", map[string]any{"addr": "203.0.113.9"}); r.Error != nil || s.D.Shield.Blocked("203.0.113.9") {
		t.Fatalf("unblock: %+v", r.Error)
	}
	// Users cannot block.
	b, _ := json.Marshal(map[string]any{"ip": "203.0.113.9", "minutes": 60})
	if r := s.D.RPC.Handle(context.Background(), userC, rpc.Request{Method: "dash.block", Params: b}); r.Error == nil {
		t.Fatal("user could block")
	}
}

func TestSecurityHeaders(t *testing.T) {
	s, _, _ := newTest(t)
	c := newClient(t, s)
	r := c.get("/app.js")
	if r.Header.Get("Content-Security-Policy") == "" || r.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("headers: %v", r.Header)
	}
	_ = url.URL{}
}
