package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"aspis/internal/model"
	"aspis/internal/rpc"
)

type dir map[string]*model.Member

func (d dir) Lookup(u string) (*model.Member, bool) { m, ok := d[u]; return m, ok }
func (d dir) AdminIPs() []string                    { return nil }

func newTestDaemon(t *testing.T, uid int) *Daemon {
	t.Helper()
	d, err := New(Config{StateDir: t.TempDir(), Socket: filepath.Join(t.TempDir(), "s.sock"), ServerName: "test", Owners: []string{"kofi"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	d.PeerUID = func(net.Conn) (int, error) { return uid, nil }
	d.LookupUser = func(u int) (string, error) {
		return map[int]string{0: "root", 1000: "kofi", 1001: "ama", 1002: "stranger"}[u], nil
	}
	d.Deps.Directory = dir{"ama": {Name: "ama", Role: model.RoleUser}}
	return d
}

// exchange runs d.handle over an in-memory pipe and returns the first reply line.
func exchange(t *testing.T, d *Daemon, send string) string {
	t.Helper()
	client, server := net.Pipe()
	defer client.Close()
	go d.handle(context.Background(), server)
	client.SetDeadline(time.Now().Add(3 * time.Second))
	go fmt.Fprint(client, send)
	line, _ := bufio.NewReader(client).ReadString('\n')
	return line
}

func TestCallerResolution(t *testing.T) {
	cases := []struct {
		uid      int
		wantErr  bool
		wantRole model.Role
		owner    bool
	}{{0, false, model.RoleAdmin, true}, {1000, false, model.RoleAdmin, true}, {1001, false, model.RoleUser, false}, {1002, true, "", false}}
	for _, tc := range cases {
		d := newTestDaemon(t, tc.uid)
		var r rpc.Response
		line := exchange(t, d, "ASPD/1 203.0.113.9\n{\"method\":\"aspd.whoami\"}\n")
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("uid %d: %q: %v", tc.uid, line, err)
		}
		if tc.wantErr {
			if r.Error == nil || r.Error.Code != rpc.CodeForbidden {
				t.Errorf("uid %d: want forbidden, got %+v", tc.uid, r)
			}
			continue
		}
		if r.Error != nil {
			t.Fatalf("uid %d: %+v", tc.uid, r.Error)
		}
		var out struct{ Caller rpc.Caller }
		_ = json.Unmarshal(r.Result, &out)
		if out.Caller.Role != tc.wantRole || out.Caller.Owner != tc.owner || out.Caller.RemoteIP != "203.0.113.9" {
			t.Errorf("uid %d: caller %+v", tc.uid, out.Caller)
		}
	}
}

func TestBadHandshakeDropped(t *testing.T) {
	d := newTestDaemon(t, 0)
	if line := exchange(t, d, "{\"method\":\"aspd.whoami\"}\n"); line != "" {
		t.Fatalf("request without handshake was served: %q", line)
	}
}

func TestUnidentifiedPeerRefused(t *testing.T) {
	d := newTestDaemon(t, 0)
	d.PeerUID = peerUID
	if _, err := d.PeerUID(nil); err == nil {
		t.Skip("platform identifies peers")
	}
	var r rpc.Response
	_ = json.Unmarshal([]byte(exchange(t, d, "ASPD/1 \n{\"method\":\"aspd.whoami\"}\n")), &r)
	if r.Error == nil || r.Error.Code != rpc.CodeForbidden {
		t.Fatalf("got %+v", r)
	}
}

func TestUserDefaults(t *testing.T) {
	s, sock := userDefaults(0, "/root", false)
	if s != DefaultStateDir || sock != DefaultSocket {
		t.Fatal("root must use system folders", s, sock)
	}
	s, sock = userDefaults(1000, "/home/k", false)
	want := filepath.Join("/home/k", ".local", "state", "aspd")
	if s != want || sock != filepath.Join(want, "aspd.sock") {
		t.Fatal("normal user must use home folders", s, sock)
	}
	if _, sock = userDefaults(1000, "/home/k", true); sock != DefaultSocket {
		t.Fatal("normal user must reach a root daemon", sock)
	}
	if s, _ = userDefaults(-1, "", false); s != DefaultStateDir {
		t.Fatal("no uid: system folders", s)
	}
}

// A normal user's `aspd rpc` cannot read root's config.json; it must still
// get a config (the socket path) instead of "permission denied".
func TestLoadConfigUnreadableFile(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs unix file modes and a non-root user")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "config.json")
	if err := os.WriteFile(p, []byte(`{"socket":"/x.sock"}`), 0o000); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ASPD_STATE", dir)
	t.Setenv("ASPD_SOCKET", "")
	c, err := LoadConfig()
	if err != nil || c.Socket == "" {
		t.Fatalf("got %+v, %v", c, err)
	}
}
