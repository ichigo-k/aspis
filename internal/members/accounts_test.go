package members

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeOS struct {
	t      *testing.T
	home   string
	keys   string
	users  map[string]bool
	groups map[string]bool
	cmds   []string
}

func (f *fakeOS) accounts() unixAccounts {
	return unixAccounts{
		Path:    filepath.Join(f.t.TempDir(), "created.json"),
		KeysDir: f.keys,
		OS:      "linux",
		Run: func(_ context.Context, name string, args ...string) error {
			f.cmds = append(f.cmds, name+" "+strings.Join(args, " "))
			if name == "useradd" {
				f.users[args[len(args)-1]] = true
			}
			return nil
		},
		Lookup: func(n string) (string, int, int, error) {
			if f.users[n] {
				return filepath.Join(f.home, n), 1000, 1000, nil
			}
			return "", 0, 0, os.ErrNotExist
		},
		GroupExist: func(g string) bool { return f.groups[g] },
	}
}

func newFakeOS(t *testing.T) *fakeOS {
	return &fakeOS{t: t, home: t.TempDir(), keys: filepath.Join(t.TempDir(), "keys"), users: map[string]bool{"root": true, "daemon": true}, groups: map[string]bool{"sudo": true}}
}

func TestUnixAccountsCreateAndKeys(t *testing.T) {
	f := newFakeOS(t)
	u := f.accounts()
	os.MkdirAll(filepath.Join(f.home, "ann"), 0o755)
	if err := u.Ensure("ann", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, true); err != nil {
		t.Fatal(err)
	}
	if f.cmds[0] != "useradd -m -s /bin/bash -- ann" {
		t.Fatalf("cmds: %v", f.cmds)
	}
	if f.cmds[1] != "usermod -aG sudo -- ann" {
		t.Fatalf("admin cmd: %v", f.cmds)
	}
	b, err := os.ReadFile(filepath.Join(f.keys, "ann"))
	if err != nil || string(b) != "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl\n" {
		t.Fatalf("keys: %q %v", b, err)
	}
	// second call: replaces keys, no second useradd, demotes
	f.cmds = nil
	if err := u.Ensure("ann", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkWzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, false); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.cmds {
		if strings.HasPrefix(c, "useradd") {
			t.Fatal("useradd ran twice")
		}
	}
	if len(f.cmds) != 1 || f.cmds[0] != "gpasswd -d ann sudo" {
		t.Fatalf("demote cmds: %v", f.cmds)
	}
	b, _ = os.ReadFile(filepath.Join(f.keys, "ann"))
	if string(b) != "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkWzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl\n" {
		t.Fatalf("keys: %q", b)
	}
}

func TestUnixAccountsWheelWhenNoSudo(t *testing.T) {
	f := newFakeOS(t)
	f.groups = map[string]bool{"wheel": true}
	u := f.accounts()
	os.MkdirAll(filepath.Join(f.home, "ann"), 0o755)
	if err := u.Ensure("ann", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, true); err != nil {
		t.Fatal(err)
	}
	if f.cmds[1] != "usermod -aG wheel -- ann" {
		t.Fatalf("cmds: %v", f.cmds)
	}
}

func TestUnixAccountsRefuseForeignAndBadNames(t *testing.T) {
	f := newFakeOS(t)
	u := f.accounts()
	for _, n := range []string{"root", "daemon", "Bad Name", "-x", "", "sshd", "a;b"} {
		if err := u.Ensure(n, []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, false); err == nil {
			t.Errorf("Ensure(%q) allowed", n)
		}
		if err := u.Disable(n); err == nil {
			t.Errorf("Disable(%q) allowed", n)
		}
	}
	f.users["carol"] = true // exists, not made by aspd
	if err := u.Ensure("carol", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, true); err == nil {
		t.Fatal("touched an account aspd did not create")
	}
	if err := u.Disable("carol"); err == nil {
		t.Fatal("disabled an account aspd did not create")
	}
	if len(f.cmds) != 0 {
		t.Fatalf("commands ran: %v", f.cmds)
	}
}

func TestUnixAccountsDisable(t *testing.T) {
	f := newFakeOS(t)
	u := f.accounts()
	os.MkdirAll(filepath.Join(f.home, "ann"), 0o755)
	if err := u.Ensure("ann", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, false); err != nil {
		t.Fatal(err)
	}
	f.cmds = nil
	if err := u.Disable("ann"); err != nil {
		t.Fatal(err)
	}
	want := []string{"usermod -L -e 1 -- ann", "pkill -KILL -u ann", "gpasswd -d ann sudo"}
	if strings.Join(f.cmds, "|") != strings.Join(want, "|") {
		t.Fatalf("cmds: %v", f.cmds)
	}
	b, _ := os.ReadFile(filepath.Join(f.keys, "ann"))
	if len(b) != 0 {
		t.Fatalf("keys not emptied: %q", b)
	}
	if err := u.Disable("ghost"); err != nil {
		t.Fatalf("missing account should be fine: %v", err)
	}
}

func TestUnixAccountsWindows(t *testing.T) {
	u := unixAccounts{OS: "windows"}
	err := u.Ensure("ann", []string{"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl"}, false)
	if err == nil || !strings.Contains(err.Error(), "Linux/Mac server") {
		t.Fatalf("err: %v", err)
	}
	if err := u.Disable("ann"); err == nil {
		t.Fatal("want error")
	}
}

func TestGithubKeysFetch(t *testing.T) {
	old := githubBase
	defer func() { githubBase = old }()
	mux := http.NewServeMux()
	mux.HandleFunc("/octocat.keys", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("key1\n\nkey2\n")) })
	mux.HandleFunc("/gone.keys", func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	mux.HandleFunc("/big.keys", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(strings.Repeat("x", 70<<10))) })
	mux.HandleFunc("/away.keys", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://evil.example/x", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	githubBase = srv.URL

	got, err := githubKeys(context.Background(), "octocat")
	if err != nil || len(got) != 2 || got[0] != "key1" || got[1] != "key2" {
		t.Fatalf("got %v %v", got, err)
	}
	for _, u := range []string{"gone", "big", "away", "bad/name"} {
		if _, err := githubKeys(context.Background(), u); err == nil {
			t.Errorf("%s should fail", u)
		}
	}
	githubBase = "http://example.com"
	if _, err := githubKeys(context.Background(), "octocat"); err == nil {
		t.Error("plain http to a non-loopback host must fail")
	}
}
