package members

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"aspis/internal/model"
)

// ---- H1: revoke and expiry must stop certificate logins ----

func TestCanLogin(t *testing.T) {
	s, acc, _, now := setup(t)
	stateDir := filepath.Dir(s.Path)
	if err := os.MkdirAll(filepath.Join(stateDir, "members"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.Path = filepath.Join(stateDir, "members", "members.json")
	s.Fetch = func(context.Context, string) ([]string, error) { return []string{pubLine(t)}, nil }
	created := unixAccounts{Path: filepath.Join(stateDir, "members", "created.json")}
	mark := func(names ...string) {
		if err := os.WriteFile(created.Path, []byte(`{"names":["`+strings.Join(names, `","`)+`"]}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	mark("temp", "perm", "gone")
	if _, err := s.Invite(ctx, owner, "github:temp", model.RoleUser, time.Hour); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Invite(ctx, owner, "github:perm", model.RoleUser, 0); err != nil {
		t.Fatal(err)
	}
	_ = acc

	if !CanLogin(stateDir, "temp", *now) || !CanLogin(stateDir, "perm", *now) {
		t.Fatal("current members must pass")
	}
	if !CanLogin(stateDir, "kephas", *now) {
		t.Fatal("an account aspd did not create (the owner) is not ours to refuse")
	}
	if CanLogin(stateDir, "gone", *now) {
		t.Fatal("an aspd account that is no longer a member must be refused")
	}
	if CanLogin(stateDir, "temp", now.Add(2*time.Hour)) {
		t.Fatal("an expired grant must be refused although the certificate is still valid")
	}
	if err := s.Revoke(owner, "perm"); err != nil {
		t.Fatal(err)
	}
	if CanLogin(stateDir, "perm", *now) {
		t.Fatal("a revoked member must be refused")
	}
	if err := os.WriteFile(s.Path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if CanLogin(stateDir, "temp", *now) {
		t.Fatal("an unreadable member list must fail closed")
	}
}

// ---- H2: GitHub identity is the numeric id ----

func TestGitHubInviteStoresNumericID(t *testing.T) {
	s, _, _, _ := setup(t)
	s.Fetch = func(context.Context, string) ([]string, error) { return []string{pubLine(t)}, nil }
	s.FetchID = func(context.Context, string) (string, error) { return "4242", nil }
	res, err := s.Invite(ctx, owner, "github:Alice", model.RoleUser, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Member.Identity; got != "github:4242" {
		t.Fatalf("identity %q, want the numeric id", got)
	}
	s.FetchID = nil
	if _, err := s.Invite(ctx, owner, "github:bob", model.RoleUser, 0); err == nil {
		t.Fatal("invite without an id lookup must fail closed")
	}
}

func TestGitHubUserID(t *testing.T) {
	old := githubAPIBase
	defer func() { githubAPIBase = old }()
	mux := http.NewServeMux()
	mux.HandleFunc("/users/Octocat", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":583231,"login":"octocat"}`)) })
	mux.HandleFunc("/users/other", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":1,"login":"someone-else"}`)) })
	mux.HandleFunc("/users/zero", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"id":0,"login":"zero"}`)) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	githubAPIBase = srv.URL
	if id, err := GitHubUserID(context.Background(), "Octocat"); err != nil || id != "583231" {
		t.Fatalf("%q %v", id, err)
	}
	for _, n := range []string{"missing", "other", "zero", "bad/name"} {
		if _, err := GitHubUserID(context.Background(), n); err == nil {
			t.Errorf("%s should fail", n)
		}
	}
}

// ---- H3: root never writes through a path the member controls ----

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	err := os.Symlink(target, link)
	if err != nil {
		// Windows without the symlink privilege: a directory junction does the same job for directories.
		if fi, e := os.Stat(target); e == nil && fi.IsDir() && runtime.GOOS == "windows" {
			if exec.Command("cmd", "/c", "mklink", "/J", link, target).Run() == nil {
				return
			}
		}
		t.Skipf("cannot create symlinks here: %v", err)
	}
}

func TestKeysNeverWrittenInsideHome(t *testing.T) {
	f := newFakeOS(t)
	u := f.accounts()
	decoy := t.TempDir() // stands for /root/.ssh
	home := filepath.Join(f.home, "ann")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, decoy, filepath.Join(home, ".ssh")) // the member swapped ~/.ssh for a link
	if err := u.Ensure("ann", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, false); err != nil {
		t.Fatal(err)
	}
	if err := u.Disable("ann"); err != nil {
		t.Fatal(err)
	}
	if ents, _ := os.ReadDir(decoy); len(ents) != 0 {
		t.Fatalf("root wrote through the member's symlink: %v", ents)
	}
	if b, err := os.ReadFile(filepath.Join(f.keys, "ann")); err != nil || len(b) != 0 {
		t.Fatalf("key file after disable: %q %v", b, err)
	}
}

func TestPlantedLinkAtKeyFileIsReplacedNotFollowed(t *testing.T) {
	f := newFakeOS(t)
	u := f.accounts()
	victim := filepath.Join(t.TempDir(), "victim")
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(f.keys, 0o755); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, victim, filepath.Join(f.keys, "ann"))
	if err := u.Ensure("ann", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(victim); string(b) != "keep" {
		t.Fatalf("the link target was overwritten: %q", b)
	}
	if fi, err := os.Lstat(filepath.Join(f.keys, "ann")); err != nil || fi.Mode()&os.ModeSymlink != 0 {
		t.Fatalf("key file is still a link: %v %v", fi, err)
	}
}

func TestKeysDirThatIsASymlinkIsRefused(t *testing.T) {
	f := newFakeOS(t)
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "keys")
	symlinkOrSkip(t, real, link)
	f.keys = link
	u := f.accounts()
	if err := u.Ensure("ann", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, false); err == nil {
		t.Fatal("a symlinked key directory must be refused")
	}
	if ents, _ := os.ReadDir(real); len(ents) != 0 {
		t.Fatalf("wrote into the link target: %v", ents)
	}
}

func TestKeysDirMustBeAbsolute(t *testing.T) {
	f := newFakeOS(t)
	f.keys = "relative/keys"
	if err := f.accounts().Ensure("ann", nil, false); err == nil {
		t.Fatal("relative key directory accepted")
	}
}

// ---- N1: a missing created.json must not let every account in ----

func TestCanLoginMissingStateFailsClosed(t *testing.T) {
	now := time.Now()
	// State dir does not exist at all (sshd pointed at the wrong place).
	if CanLogin(filepath.Join(t.TempDir(), "nope"), "alice", now) {
		t.Fatal("missing state dir must refuse")
	}
	// members.json exists but created.json is gone: the list of aspd accounts is lost.
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "members"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "members", "members.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if CanLogin(dir, "alice", now) {
		t.Fatal("members.json without created.json must refuse")
	}
	// created.json unreadable (a directory) also refuses.
	dir2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir2, "members", "created.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	if CanLogin(dir2, "alice", now) {
		t.Fatal("unreadable created.json must refuse")
	}
	// Fresh server: state dir exists, aspd made no accounts yet. The owner passes.
	if !CanLogin(t.TempDir(), "kephas", now) {
		t.Fatal("a fresh state dir has no aspd accounts to refuse")
	}
}

// ---- N2: revoke removes the home key file without following member links ----

func TestDisableRemovesHomeKeysSafely(t *testing.T) {
	f := newFakeOS(t)
	u := f.accounts()
	ssh := filepath.Join(f.home, "ann", ".ssh")
	os.MkdirAll(ssh, 0o755)
	if err := u.Ensure("ann", nil, false); err != nil {
		t.Fatal(err)
	}
	ak := filepath.Join(ssh, "authorized_keys")
	os.WriteFile(ak, []byte("ssh-ed25519 AAAA member-added\n"), 0o600)
	if err := u.Disable("ann"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(ak); !os.IsNotExist(err) {
		t.Fatalf("home authorized_keys still there: %v", err)
	}

	// .ssh replaced by a link to another folder: the target must be left alone.
	if err := u.Ensure("bob", nil, false); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	victim := filepath.Join(outside, "authorized_keys")
	os.WriteFile(victim, []byte("keep\n"), 0o600)
	os.MkdirAll(filepath.Join(f.home, "bob"), 0o755)
	if err := os.Symlink(outside, filepath.Join(f.home, "bob", ".ssh")); err != nil {
		t.Skip("symlinks not available:", err)
	}
	if err := u.Disable("bob"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(victim); err != nil || string(b) != "keep\n" {
		t.Fatalf("followed a member link: %q %v", b, err)
	}
}
