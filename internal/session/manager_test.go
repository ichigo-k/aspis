package session

import (
	"context"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aspis/internal/auditlog"
	"aspis/internal/svc"
)

// pipeRW joins a reader and a writer into the io.ReadWriter AttachGuest wants.
type pipeRW struct {
	r *ioPipe
	w *syncBuf
}
type ioPipe struct{ ch chan []byte }

func (p *pipeRW) Read(b []byte) (int, error) {
	d, ok := <-p.r.ch
	if !ok {
		return 0, os.ErrClosed
	}
	return copy(b, d), nil
}
func (p *pipeRW) Write(b []byte) (int, error) { return p.w.Write(b) }

func newManager(t *testing.T, r *rig) (*Manager, string) {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "activity.log")
	lg, err := auditlog.Open(logPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lg.Close() })
	m := &Manager{
		Log:        lg,
		LookupUser: func(owner string) (*user.User, error) { return &user.User{Uid: "1000", Username: owner}, nil },
		dial: func(u *user.User, name string) (net.Conn, error) {
			if u.Uid != "1000" || name != "work" {
				return nil, errNoSession
			}
			return r.ln.dial(), nil
		},
	}
	return m, logPath
}

func TestManagerGuestCommandIsLogged(t *testing.T) {
	r := newRig(t)
	m, logPath := newManager(t, r)

	rw := &pipeRW{r: &ioPipe{ch: make(chan []byte, 4)}, w: &syncBuf{}}
	done := make(chan error, 1)
	go func() {
		done <- m.AttachGuest(context.Background(),
			svc.GuestAttach{Owner: "alice", Session: "work", Guest: "bob", Cols: 80, Rows: 24}, rw)
	}()
	r.waitAttached(1)
	rw.r.ch <- []byte("whoami\r")
	eventually(t, "command in the activity log", func() bool {
		b, _ := os.ReadFile(logPath)
		s := string(b)
		return strings.Contains(s, `"type":"command"`) && strings.Contains(s, "bob ran: whoami") && strings.Contains(s, `"actor":"bob"`)
	})
	if !strings.Contains(r.term.typed(), "whoami") {
		t.Fatalf("shell got %q", r.term.typed())
	}

	// output reaches the guest
	r.term.print("alice\r\n")
	eventually(t, "output to guest", func() bool { return strings.Contains(rw.w.String(), "alice") })

	// kicking ends AttachGuest
	if err := m.KickGuest("alice", "work", "bob"); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("AttachGuest did not return after kick")
	}
}

func TestManagerExistsAndGuests(t *testing.T) {
	r := newRig(t)
	m, _ := newManager(t, r)
	if !m.Exists("alice", "work") {
		t.Fatal("work should exist")
	}
	if m.Exists("alice", "other") {
		t.Fatal("other should not exist")
	}
	g := r.attach(Hello{Guest: true, Name: "bob"})
	_ = g
	eventually(t, "guest listed", func() bool {
		gs := m.Guests("alice", "work")
		return len(gs) == 1 && gs[0] == "bob"
	})
}

func TestManagerGuestOnMissingSession(t *testing.T) {
	r := newRig(t)
	m, _ := newManager(t, r)
	rw := &pipeRW{r: &ioPipe{ch: make(chan []byte)}, w: &syncBuf{}}
	if err := m.AttachGuest(context.Background(), svc.GuestAttach{Owner: "alice", Session: "nope", Guest: "bob"}, rw); err == nil {
		t.Fatal("attached to a session that does not exist")
	}
}
