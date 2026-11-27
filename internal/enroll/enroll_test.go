package enroll

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aspis/internal/rpc"
	"aspis/internal/svc"
)

type blockShield struct{ blocked map[string]bool }

func (b blockShield) RecordFailure(string, string) {}
func (b blockShield) Blocked(ip string) bool       { return b.blocked[ip] }

func newServer(t *testing.T, sh svc.Shield) (*Server, *httptest.Server) {
	t.Helper()
	d := &svc.Deps{StateDir: t.TempDir(), Shield: sh}
	d.RegisterEnroll("echo", func(_ context.Context, r svc.EnrollRequest) (any, error) {
		return map[string]string{"ip": r.IP}, nil
	})
	d.RegisterEnroll("deny", func(context.Context, svc.EnrollRequest) (any, error) {
		return nil, rpc.Errorf(rpc.CodeForbidden, "no")
	})
	s, err := New(d, Config{}, d.Path("enroll"))
	if err != nil {
		t.Fatal(err)
	}
	return s, httptest.NewServer(s.Handler())
}

func TestRoutesAndErrors(t *testing.T) {
	_, ts := newServer(t, nil)
	defer ts.Close()
	post := func(path, body string) int {
		r, err := http.Post(ts.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if c := post("/v1/enroll", `{"kind":"echo","params":{}}`); c != 200 {
		t.Fatalf("echo = %d", c)
	}
	if c := post("/v1/enroll", `{"kind":"deny","params":{}}`); c != 403 {
		t.Fatalf("deny = %d", c)
	}
	if c := post("/v1/enroll", `{"kind":"nope"}`); c != 404 {
		t.Fatalf("unknown kind = %d", c)
	}
	if c := post("/v1/enroll", `not json`); c != 400 {
		t.Fatalf("bad json = %d", c)
	}
	if c := post("/v1/enroll", `{"kind":"echo","params":"`+strings.Repeat("x", 20000)+`"}`); c != 413 {
		t.Fatalf("big body = %d", c)
	}
	if c := post("/other", `{}`); c != 404 {
		t.Fatalf("other route = %d", c)
	}
	r, _ := http.Get(ts.URL + "/v1/enroll")
	r.Body.Close()
	if r.StatusCode != 405 {
		t.Fatalf("GET = %d", r.StatusCode)
	}
}

func TestRateLimitAndShieldBlock(t *testing.T) {
	_, ts := newServer(t, blockShield{blocked: map[string]bool{}})
	defer ts.Close()
	var last int
	for i := 0; i < rateMax+3; i++ {
		r, err := http.Post(ts.URL+"/v1/enroll", "application/json", strings.NewReader(`{"kind":"echo"}`))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		last = r.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("after %d requests status = %d", rateMax+3, last)
	}

	_, ts2 := newServer(t, blockShield{blocked: map[string]bool{"127.0.0.1": true}})
	defer ts2.Close()
	r, _ := http.Post(ts2.URL+"/v1/enroll", "application/json", strings.NewReader(`{"kind":"echo"}`))
	r.Body.Close()
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("blocked address got %d", r.StatusCode)
	}
}

func TestTLS13PinnedClient(t *testing.T) {
	s, _ := newServer(t, nil)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.Serve(ctx, ln)
	addr := ln.Addr().String()

	var out struct{ IP string }
	if err := Post(ctx, addr, FormatPin(s.Pin()), "echo", map[string]string{}, &out); err != nil || out.IP != "127.0.0.1" {
		t.Fatalf("pinned call: %v %+v", err, out)
	}
	if err := Post(ctx, addr, FormatPin("AAAAAAAAAAAAAAAA"), "echo", map[string]string{}, nil); err == nil || !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("wrong pin accepted: %v", err)
	}
	if err := Post(ctx, addr, "SHORT", "echo", nil, nil); err == nil {
		t.Fatal("short pin accepted")
	}

	// TLS 1.2 must be refused.
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 3 * time.Second}, "tcp", addr,
		&tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12})
	if err == nil {
		conn.Close()
		t.Fatal("TLS 1.2 accepted")
	}
}

func TestCertIsKeptAcrossRestarts(t *testing.T) {
	d := &svc.Deps{StateDir: t.TempDir()}
	a, err := New(d, Config{}, d.Path("e"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(d, Config{}, d.Path("e"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Pin() != b.Pin() {
		t.Fatal("fingerprint changed on restart; every pending invite would break")
	}
}
