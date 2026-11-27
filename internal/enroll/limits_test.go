package enroll

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aspis/internal/svc"
)

// M3: polls have their own budget, so a burst of other requests from the same
// address cannot starve a person who is waiting to sign in.
func TestPollsHaveTheirOwnBudget(t *testing.T) {
	s, ts := newServer(t, nil)
	defer ts.Close()
	s.D.RegisterEnroll("login.poll", func(context.Context, svc.EnrollRequest) (any, error) { return map[string]string{}, nil })
	post := func(kind string) int {
		r, err := http.Post(ts.URL+"/v1/enroll", "application/json", strings.NewReader(`{"kind":"`+kind+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	for i := 0; i < rateMax+2; i++ {
		post("echo")
	}
	if c := post("echo"); c != http.StatusTooManyRequests {
		t.Fatalf("echo not limited: %d", c)
	}
	if c := post("login.poll"); c != 200 {
		t.Fatalf("poll starved by other requests: %d", c)
	}
}

func TestIPv6RateLimitBySlash64(t *testing.T) {
	if addrKey("2001:db8::1") != addrKey("2001:db8::ffff:1") {
		t.Fatal("same /64 gave different keys")
	}
	if addrKey("2001:db8:0:1::1") == addrKey("2001:db8::1") {
		t.Fatal("different /64 gave the same key")
	}
	if addrKey("1.2.3.4") != "1.2.3.4" {
		t.Fatal("IPv4 changed")
	}
}

func TestIdleAddressesAreSwept(t *testing.T) {
	s, _ := newServer(t, nil)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.allow("1.1.1.1", rateMax)
	now = now.Add(2 * rateWindow)
	s.allow("2.2.2.2", rateMax)
	if _, ok := s.seen["1.1.1.1"]; ok {
		t.Fatal("idle address kept")
	}
}

// L5: a damaged certificate is not silently replaced (that would change the pin).
func TestDamagedCertIsNotReplaced(t *testing.T) {
	dir := t.TempDir()
	if _, err := loadOrCreateCert(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cert.pem"), []byte("junk"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadOrCreateCert(dir); err == nil {
		t.Fatal("damaged certificate was replaced")
	}
}
