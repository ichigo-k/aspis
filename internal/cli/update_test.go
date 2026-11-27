package cli

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"aspis/internal/update"
)

func updateEnv(t *testing.T, tag string, status int) *Env {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"tag_name":"` + tag + `"}`))
	}))
	t.Cleanup(s.Close)
	return &Env{
		SSHDir: filepath.Join(t.TempDir(), ".ssh"),
		Update: &update.Checker{URL: s.URL, CacheFile: filepath.Join(t.TempDir(), "u.json")},
	}
}

func withVersion(t *testing.T, v string) {
	old := Version
	Version = v
	t.Cleanup(func() { Version = old })
}

func TestUpdateCommandShowsHint(t *testing.T) {
	withVersion(t, "1.0.0")
	env := updateEnv(t, "v1.1.0", 200)
	code, out, _ := runEnv(t, env, "update")
	if code != 0 || !strings.Contains(out, "Newer version: v1.1.0") || !strings.Contains(out, update.ReleasesURL) {
		t.Fatal(code, out)
	}
}

func TestNoticeOnlyWhenAllowedAndNewer(t *testing.T) {
	withVersion(t, "1.0.0")
	env := updateEnv(t, "v1.1.0", 200)
	env.UpdateNotice = true
	_, _, errs := runEnv(t, env, "ls")
	if !strings.Contains(errs, "1.1.0 is out") {
		t.Fatalf("want notice, got %q", errs)
	}
	env = updateEnv(t, "v1.1.0", 200) // notice not allowed (not a terminal)
	if _, _, errs := runEnv(t, env, "ls"); strings.Contains(errs, "is out") {
		t.Fatalf("no notice expected: %q", errs)
	}
	env = updateEnv(t, "v1.1.0", 500) // server error: silent
	env.UpdateNotice = true
	if _, _, errs := runEnv(t, env, "ls"); strings.Contains(errs, "is out") {
		t.Fatalf("no notice on error: %q", errs)
	}
}
