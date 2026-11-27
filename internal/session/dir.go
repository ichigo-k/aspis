package session

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const sockSuffix = ".sock"

// Where a user's session sockets live depends on the system (see sessionDir in
// tty_unix.go and tty_windows.go). On every system the directory must be a real
// directory owned by that user and closed to other users, and asp checks that
// before it trusts anything inside.

// Dir is u's session socket directory.
func Dir(u *user.User) string { return sessionDir(u) }

// Self returns the user running this process.
func Self() (*user.User, error) { return user.Current() }

func sameUser(a, b *user.User) bool { return a != nil && b != nil && a.Uid == b.Uid }

func socketPath(dir, name string) string { return filepath.Join(dir, name+sockSuffix) }

// Listen creates the socket for a new session owned by the current user.
// It fails if a live session already has the name and replaces a stale socket.
func Listen(name string) (net.Listener, error) {
	if err := ValidName(name); err != nil {
		return nil, err
	}
	me, err := Self()
	if err != nil {
		return nil, err
	}
	dir := Dir(me)
	if err := ensureDir(dir, me); err != nil {
		return nil, err
	}
	return listenIn(dir, name)
}

func listenIn(dir, name string) (net.Listener, error) {
	path := socketPath(dir, name)
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		c.Close()
		return nil, fmt.Errorf("session %q already exists", name)
	}
	_ = os.Remove(path)
	ln, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(path, 0o600)
	return ln, nil
}

// Dial connects to u's session. The directory and socket must belong to u.
func Dial(u *user.User, name string) (net.Conn, error) {
	if err := ValidName(name); err != nil {
		return nil, err
	}
	dir := Dir(u)
	if err := checkDir(dir, u); err != nil {
		return nil, fmt.Errorf("%w: %s", errNoSession, name)
	}
	if err := checkSocket(socketPath(dir, name), u); err != nil {
		return nil, fmt.Errorf("%w: %s", errNoSession, name)
	}
	return dialIn(dir, name)
}

func dialIn(dir, name string) (net.Conn, error) {
	c, err := net.DialTimeout("unix", socketPath(dir, name), 3*time.Second)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || isRefused(err) {
			return nil, fmt.Errorf("%w: %s", errNoSession, name)
		}
		return nil, err
	}
	return c, nil
}

// IsNoSession reports whether err means the session does not exist.
func IsNoSession(err error) bool { return errors.Is(err, errNoSession) }

// List returns u's live sessions, oldest first. Sockets with no host behind
// them (the host was killed) are removed when the caller owns them.
func List(u *user.User) ([]Info, error) {
	dir := Dir(u)
	if err := checkDir(dir, u); err != nil {
		return nil, nil // no directory means no sessions
	}
	me, _ := Self()
	return listIn(dir, sameUser(me, u))
}

func listIn(dir string, cleanStale bool) ([]Info, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Info
	for _, e := range ents {
		name, ok := strings.CutSuffix(e.Name(), sockSuffix)
		if !ok || ValidName(name) != nil {
			continue
		}
		c, err := dialIn(dir, name)
		if err != nil {
			if cleanStale && IsNoSession(err) {
				_ = os.Remove(socketPath(dir, name))
			}
			continue
		}
		in, err := Request(c, Hello{Mode: ModeInfo})
		if err != nil {
			continue
		}
		out = append(out, in)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out, nil
}

// waitForSocket waits up to 5s for a freshly spawned host to accept connections.
func waitForSocket(dir, name string) error {
	for i := 0; i < 50; i++ {
		if c, err := dialIn(dir, name); err == nil {
			c.Close()
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("session host did not start (see %s)", filepath.Join(dir, name+".log"))
}
