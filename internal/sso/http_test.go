package sso

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

var scopeSeen atomic.Value

// useServer points every provider URL at srv and allows plain http for the test.
func useServer(t *testing.T, srv *httptest.Server) {
	t.Helper()
	oldG, oldA, oldD, oldT, oldU, oldI := GitHubLoginBase, GitHubAPIBase, GoogleDeviceURL, GoogleTokenURL, GoogleUserinfoURL, allowInsecureHTTP
	GitHubLoginBase, GitHubAPIBase = srv.URL, srv.URL
	GoogleDeviceURL, GoogleTokenURL, GoogleUserinfoURL = srv.URL+"/g/device", srv.URL+"/g/token", srv.URL+"/g/userinfo"
	allowInsecureHTTP = true
	t.Cleanup(func() {
		GitHubLoginBase, GitHubAPIBase, GoogleDeviceURL, GoogleTokenURL, GoogleUserinfoURL, allowInsecureHTTP = oldG, oldA, oldD, oldT, oldU, oldI
	})
}

func TestGitHubProviderHTTP(t *testing.T) {
	var tokenCalls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/login/device/code", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_id") != "cid" || r.Header.Get("Accept") != "application/json" {
			http.Error(w, "bad", 400)
			return
		}
		scopeSeen.Store(r.Form.Get("scope"))
		w.Write([]byte(`{"device_code":"` + devCode + `","user_code":"WDJB-MJHT","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`))
	})
	mux.HandleFunc("/login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_secret") != cliSecret || r.Form.Get("device_code") != devCode ||
			r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" {
			w.Write([]byte(`{"error":"incorrect_client_credentials"}`))
			return
		}
		switch atomic.AddInt32(&tokenCalls, 1) {
		case 1:
			w.Write([]byte(`{"error":"authorization_pending"}`))
		case 2:
			w.Write([]byte(`{"error":"slow_down","interval":10}`))
		case 3:
			w.Write([]byte(`{"error":"access_denied"}`))
		case 4:
			w.Write([]byte(`{"error":"expired_token"}`))
		case 5:
			w.Write([]byte(`{"error":"leaks ` + cliSecret + `"}`))
		default:
			w.Write([]byte(`{"access_token":"` + token + `","token_type":"bearer"}`))
		}
	})
	authed := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer "+token {
				http.Error(w, "no", 401)
				return
			}
			h(w, r)
		}
	}
	mux.HandleFunc("/user", authed(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":583231,"login":"Octo-Cat"}`)) }))
	mux.HandleFunc("/user/memberships/orgs/acme", authed(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"state":"active"}`)) }))
	mux.HandleFunc("/user/memberships/orgs/pendingorg", authed(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"state":"pending"}`)) }))
	mux.HandleFunc("/orgs/acme/teams/ops/memberships/octo-cat", authed(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"state":"active"}`)) }))
	mux.HandleFunc("/orgs/acme/teams/dev/memberships/octo-cat", authed(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"state":"pending"}`)) }))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	useServer(t, srv)

	p := github{}
	d, err := p.Start(ctx, "cid", false)
	if err != nil || d.DeviceCode != devCode || d.UserCode != "WDJB-MJHT" || d.Interval != 5 {
		t.Fatalf("%+v %v", d, err)
	}
	if scopeSeen.Load() != "read:user" {
		t.Fatalf("scope %v", scopeSeen.Load())
	}
	if _, err := p.Start(ctx, "cid", true); err != nil || scopeSeen.Load() != "read:user read:org" {
		t.Fatalf("scope %v %v", scopeSeen.Load(), err)
	}
	if _, err := p.Start(ctx, "other", false); err == nil {
		t.Fatal("bad client accepted")
	}
	for i, want := range []error{ErrPending, ErrSlowDown, ErrDenied, ErrExpired} {
		if _, err := p.Poll(ctx, "cid", cliSecret, devCode); err != want {
			t.Fatalf("poll %d: %v want %v", i, err, want)
		}
	}
	_, err = p.Poll(ctx, "cid", cliSecret, devCode) // provider error text must not be echoed
	if err == nil || strings.Contains(err.Error(), cliSecret) || strings.Contains(err.Error(), srv.URL) {
		t.Fatalf("error text: %v", err)
	}
	tok, err := p.Poll(ctx, "cid", cliSecret, devCode)
	if err != nil || tok != token {
		t.Fatalf("%q %v", tok, err)
	}
	if _, err := p.Poll(ctx, "cid", "wrong", devCode); err == nil || err == ErrPending {
		t.Fatalf("wrong secret: %v", err)
	}
	id, err := p.Identity(ctx, token)
	if err != nil || id.ID != "github:583231" || id.Login != "octo-cat" {
		t.Fatalf("%+v %v", id, err)
	}
	if _, err := p.Identity(ctx, "bad"); err == nil {
		t.Fatal("bad token accepted")
	}
	for _, c := range []struct {
		org, team string
		want      bool
	}{
		{"acme", "", true}, {"acme", "ops", true}, {"acme", "dev", false}, // pending team membership is not membership
		{"pendingorg", "", false}, {"nosuch", "", false}, {"acme", "nosuch", false},
		{"bad/org", "", false}, {"acme", "../x", false},
	} {
		got, err := p.InOrg(ctx, token, "octo-cat", c.org, c.team)
		if err != nil || got != c.want {
			t.Errorf("%s/%s: %v %v want %v", c.org, c.team, got, err, c.want)
		}
	}
}

func TestGoogleProviderHTTP(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/g/device", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("scope") != "openid email profile" || r.Form.Get("client_id") != "cid" {
			http.Error(w, "bad", 400)
			return
		}
		w.Write([]byte(`{"device_code":"` + devCode + `","user_code":"GQVQ-JKEC","verification_url":"https://www.google.com/device","expires_in":1800,"interval":5}`))
	})
	mux.HandleFunc("/g/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("client_secret") != cliSecret {
			w.WriteHeader(401)
			w.Write([]byte(`{"error":"invalid_client"}`))
			return
		}
		w.WriteHeader(428) // Google answers pending with an error status
		w.Write([]byte(`{"error":"authorization_pending"}`))
	})
	mux.HandleFunc("/g/userinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "no", 401)
			return
		}
		w.Write([]byte(`{"email":"Zed@Example.com","email_verified":true,"hd":"Example.com"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	useServer(t, srv)

	p := google{}
	d, err := p.Start(ctx, "cid", false)
	if err != nil || d.VerificationURI != "https://www.google.com/device" || d.ExpiresIn != 1800 {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := p.Poll(ctx, "cid", cliSecret, devCode); err != ErrPending {
		t.Fatal(err)
	}
	if _, err := p.Poll(ctx, "cid", "wrong", devCode); err == nil || err == ErrPending {
		t.Fatal(err)
	}
	id, err := p.Identity(ctx, token)
	if err != nil || id.ID != "google:zed@example.com" || id.Domain != "example.com" || !id.Verified || id.NameHint != "zed" {
		t.Fatalf("%+v %v", id, err)
	}
	if in, _ := p.InOrg(ctx, token, "x", "acme", ""); in {
		t.Fatal("google has no orgs")
	}
}

func TestProviderCallLimits(t *testing.T) {
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"login":"` + strings.Repeat("a", 2<<20) + `"}`))
	}))
	defer big.Close()
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, big.URL, http.StatusFound)
	}))
	defer redir.Close()

	// https only: a plain http URL is refused before any request is made.
	if _, err := call(ctx, "GET", big.URL, nil, "", nil); err == nil {
		t.Fatal("http accepted")
	}
	old := allowInsecureHTTP
	allowInsecureHTTP = true
	defer func() { allowInsecureHTTP = old }()
	var out map[string]any
	if _, err := call(ctx, "GET", big.URL, nil, "", &out); err == nil {
		t.Fatal("2MB body accepted")
	}
	if status, _ := call(ctx, "GET", redir.URL, nil, "", nil); status != http.StatusFound {
		t.Fatalf("redirect followed: %d", status)
	}
	if _, err := call(ctx, "GET", "http://127.0.0.1:1/", nil, "", nil); err == nil || !errors.Is(err, errUnreachable) {
		t.Fatalf("%v", err)
	}
}
