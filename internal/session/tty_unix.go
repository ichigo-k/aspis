//go:build !windows

package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"
)

// ptyTerm is a shell on a real PTY.
type ptyTerm struct {
	*os.File
	cmd *exec.Cmd
}

// StartPTY starts the user's shell on a new PTY of the given size.
func StartPTY(cols, rows uint16) (Terminal, error) {
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell)
	cmd.Env = os.Environ()
	if os.Getenv("TERM") == "" {
		cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	}
	if cols == 0 || rows == 0 {
		cols, rows = 80, 24
	}
	f, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: cols, Rows: rows})
	if err != nil {
		return nil, fmt.Errorf("start %s: %w", shell, err)
	}
	return &ptyTerm{File: f, cmd: cmd}, nil
}

func (p *ptyTerm) Resize(cols, rows uint16) error {
	return pty.Setsize(p.File, &pty.Winsize{Cols: cols, Rows: rows})
}

func (p *ptyTerm) Wait() (int, error) {
	err := p.cmd.Wait()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			return 128 + int(ws.Signal()), nil
		}
		return ee.ExitCode(), nil
	}
	return 0, err
}

// Close hangs up the shell: SIGHUP now, SIGKILL if it is still there after 3s.
func (p *ptyTerm) Close() error {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Signal(syscall.SIGHUP)
		proc := p.cmd.Process
		time.AfterFunc(3*time.Second, func() { _ = proc.Kill() }) // harmless if already gone
	}
	return p.File.Close()
}

// sessionDir is /tmp/aspd-<uid> rather than /run/user because logind deletes
// /run/user/<uid> when the user's last login ends, which would orphan exactly
// the sessions meant to outlive a login. Like tmux, asp trusts the directory
// only if it is a real directory owned by the user with mode 0700.
func sessionDir(u *user.User) string { return "/tmp/aspd-" + u.Uid }

func isRefused(err error) bool { return errors.Is(err, syscall.ECONNREFUSED) }

// allUsers finds every user who has a session directory.
func allUsers() ([]*user.User, error) {
	dirs, err := filepath.Glob("/tmp/aspd-*")
	if err != nil {
		return nil, err
	}
	var out []*user.User
	for _, d := range dirs {
		if u, err := user.LookupId(strings.TrimPrefix(filepath.Base(d), "aspd-")); err == nil {
			out = append(out, u)
		}
	}
	return out, nil
}

func ownedBy(fi os.FileInfo, u *user.User) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && strconv.FormatUint(uint64(st.Uid), 10) == u.Uid
}

// ensureDir makes u's socket directory, or fails if it is not safe.
func ensureDir(dir string, u *user.User) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return checkDir(dir, u)
}

// checkDir requires a real directory (not a link) owned by u, closed to others.
func checkDir(dir string, u *user.User) error {
	fi, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is not a plain directory", dir)
	}
	if !ownedBy(fi, u) {
		return fmt.Errorf("%s is not owned by %s", dir, u.Username)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s is open to other users (mode %o)", dir, fi.Mode().Perm())
	}
	return nil
}

// checkSocket requires a socket file owned by u.
func checkSocket(path string, u *user.User) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%s is not a socket", path)
	}
	if !ownedBy(fi, u) {
		return fmt.Errorf("%s is not owned by %s", path, u.Username)
	}
	return nil
}

// SpawnHost starts `<this program> session host` detached from the caller's
// terminal and session, then waits for its socket. It outlives the SSH login.
func SpawnHost(name string, cols, rows uint16) error {
	if err := ValidName(name); err != nil {
		return err
	}
	me, err := Self()
	if err != nil {
		return err
	}
	dir := sessionDir(me)
	if err := ensureDir(dir, me); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	logf, err := os.OpenFile(filepath.Join(dir, name+".log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd := exec.Command(exe, "session", "host",
		"--cols", strconv.Itoa(int(cols)), "--rows", strconv.Itoa(int(rows)), name)
	cmd.Stdout, cmd.Stderr = logf, logf
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return waitForSocket(dir, name)
}

// RawMode puts f into raw mode and returns the function that restores it.
// When f is not a terminal it does nothing.
func RawMode(f *os.File) (restore func(), err error) {
	fd := int(f.Fd())
	if !term.IsTerminal(fd) {
		return func() {}, nil
	}
	old, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	return func() { _ = term.Restore(fd, old) }, nil
}

// TerminalSize returns the size of f, or 80x24 if it is not a terminal.
func TerminalSize(f *os.File) (cols, rows uint16) {
	w, h, err := term.GetSize(int(f.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		return 80, 24
	}
	return uint16(w), uint16(h)
}

// WatchResize sends f's size each time the window changes, until ctx ends.
func WatchResize(ctx context.Context, f *os.File) <-chan [2]uint16 {
	out := make(chan [2]uint16, 1)
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGWINCH)
	go func() {
		defer signal.Stop(sig)
		defer close(out)
		for {
			select {
			case <-sig:
				c, r := TerminalSize(f)
				select {
				case out <- [2]uint16{c, r}:
				default: // a newer size is already waiting
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return out
}
