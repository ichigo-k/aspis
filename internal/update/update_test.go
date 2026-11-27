package update

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fake(t *testing.T, status int, body string) (*httptest.Server, *int32) {
	t.Helper()
	var hits int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s, &hits
}

func TestLatestFetchesThenUsesCache(t *testing.T) {
	s, hits := fake(t, 200, `{"tag_name":"v1.2.0"}`)
	now := time.Now()
	c := &Checker{URL: s.URL, CacheFile: filepath.Join(t.TempDir(), "sub", "u.json"), Now: func() time.Time { return now }}
	for i := 0; i < 2; i++ {
		got, err := c.Latest(context.Background())
		if err != nil || got != "v1.2.0" {
			t.Fatal(got, err)
		}
	}
	if *hits != 1 {
		t.Fatalf("want 1 call, got %d", *hits)
	}
	now = now.Add(25 * time.Hour)
	if _, err := c.Latest(context.Background()); err != nil || *hits != 2 {
		t.Fatalf("stale cache must refetch: %v hits=%d", err, *hits)
	}
}

func TestLatestErrors(t *testing.T) {
	s, _ := fake(t, 404, `{}`)
	c := &Checker{URL: s.URL, CacheFile: filepath.Join(t.TempDir(), "u.json")}
	if _, err := c.Latest(context.Background()); err == nil {
		t.Fatal("want error on 404")
	}
	s2, _ := fake(t, 200, `not json`)
	c = &Checker{URL: s2.URL}
	if _, err := c.Latest(context.Background()); err == nil {
		t.Fatal("want error on bad json")
	}
}

func TestLatestSlowServerTimesOut(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer s.Close()
	c := &Checker{URL: s.URL, Client: &http.Client{Timeout: 100 * time.Millisecond}}
	start := time.Now()
	if _, err := c.Latest(context.Background()); err == nil || time.Since(start) > 3*time.Second {
		t.Fatal("want quick error", err)
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		cur, lat string
		want     bool
	}{
		{"1.0.0", "v1.0.1", true},
		{"v1.2.0", "v1.10.0", true},
		{"1.2.0", "v1.2.0", false},
		{"1.3.0", "v1.2.9", false},
		{"dev", "v9.9.9", false},
		{"1.0.0", "garbage", false},
		{"1.0.0-rc1", "v1.0.1", true},
	}
	for _, c := range cases {
		if got := Newer(c.cur, c.lat); got != c.want {
			t.Errorf("Newer(%q,%q)=%v", c.cur, c.lat, got)
		}
	}
}

func TestDetectMethodAndCommand(t *testing.T) {
	if DetectMethod("/opt/homebrew/Cellar/asp/1.0/bin/asp") != Brew {
		t.Error("brew")
	}
	if DetectMethod(`C:\Users\me\scoop\apps\asp\current\asp.exe`) != Scoop {
		t.Error("scoop")
	}
	if DetectMethod("/home/me/.local/bin/asp") != Script {
		t.Error("script")
	}
	if UpgradeCommand(Brew, "aspd", "linux") != "brew upgrade aspd" {
		t.Error("brew cmd")
	}
	if !strings.Contains(UpgradeCommand(Script, "aspd", "linux"), "--server") {
		t.Error("aspd script cmd")
	}
	if !strings.Contains(UpgradeCommand(Script, "asp", "windows"), "install.ps1") {
		t.Error("windows cmd")
	}
}

func TestDisabled(t *testing.T) {
	t.Setenv(EnvOff, "1")
	if !Disabled() {
		t.Fatal("should be off")
	}
	t.Setenv(EnvOff, "")
	if Disabled() {
		t.Fatal("should be on")
	}
}

func TestNonInteractiveOutputIsNotATerminal(t *testing.T) {
	if IsTerminal(&bytes.Buffer{}) {
		t.Fatal("a buffer is not a terminal")
	}
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if IsTerminal(f) {
		t.Fatal("a plain file is not a terminal")
	}
}

func TestCacheHitNeedsNoNetwork(t *testing.T) {
	s, hits := fake(t, 200, `{"tag_name":"v2.0.0"}`)
	c := &Checker{URL: s.URL, CacheFile: filepath.Join(t.TempDir(), "u.json")}
	if _, err := c.Latest(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.Close() // server gone: a fresh cache must still answer
	got, err := c.Latest(context.Background())
	if err != nil || got != "v2.0.0" || *hits != 1 {
		t.Fatal(got, err, *hits)
	}
}

func TestOlderAndSameReleaseGiveNoNotice(t *testing.T) {
	for _, tag := range []string{"v1.0.0", "v0.9.0"} {
		s, _ := fake(t, 200, `{"tag_name":"`+tag+`"}`)
		got, err := (&Checker{URL: s.URL}).Latest(context.Background())
		if err != nil || Newer("1.0.0", got) {
			t.Fatalf("%s: no notice expected (%v)", tag, err)
		}
	}
}
