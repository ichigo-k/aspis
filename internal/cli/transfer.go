package cli

// File transfer (push, pull, cp) and port forwarding (fwd).
//
// Transfers speak the resumable protocol in internal/transfer to `aspd xfer`
// over a plain `ssh <server> aspd xfer` exec channel. If aspd is not installed
// on the server, they fall back to scp exactly like earlier versions did.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"aspis/internal/transfer"
)

func init() {
	Register(&Command{Name: "push", Usage: "[-q] <local>... <server>:<path>", Summary: "upload files (resumable)", Run: runXferPush})
	Register(&Command{Name: "pull", Usage: "[-q] <server>:<path>... <local>", Summary: "download files (resumable)", Run: runXferPull})
	Register(&Command{Name: "cp", Usage: "[-r] [-p] [-q] <src>... <dst>", Summary: "copy files, scp syntax (resumable)", Run: runXferCp})
	Register(&Command{Name: "fwd", Usage: "<server> [<local>:]<port> [--remote-host <host>]", Summary: "forward a port", Run: runXferFwd})
}

const (
	xferMaxRetries = 30 // failed connections in a row before giving up
	xferMaxWait    = 15 * time.Second
)

// errNoAspd means the server cannot run `aspd xfer`; callers fall back to scp.
var errNoAspd = errors.New("aspd xfer is not available")

// xferCommand is what runs on the server.
var xferCommand = []string{"aspd", "xfer"}

// dialXfer opens a transfer session to a saved server and completes hello.
// It returns an error wrapping errNoAspd when aspd is missing or too old.
// Tests replace it with an in-process server (transfer.Loopback).
var dialXfer = sshDialXfer

func sshDialXfer(env *Env, server string) (*transfer.Client, error) {
	sshArgs := append([]string{"-T"}, xferKeepAlive...)
	cmd := env.Runner().Command(env.Context(), server, sshArgs, xferCommand)
	if cmd == nil {
		return nil, fmt.Errorf("%w: no ssh runner", errNoAspd)
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	p := &procStream{cmd: cmd, in: in, out: out}
	cmd.Stderr = &p.stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("cannot run ssh (is OpenSSH installed?): %w", err)
	}
	cl := transfer.NewClient(p)
	if herr := cl.Hello(); herr != nil {
		cerr := p.Close()
		msg := strings.TrimSpace(p.stderr.String())
		var ee *exec.ExitError
		if errors.As(cerr, &ee) && ee.ExitCode() == sshExitConnLost {
			if msg == "" {
				msg = cerr.Error()
			}
			return nil, fmt.Errorf("cannot connect to %s: %s", server, msg)
		}
		if msg == "" {
			msg = herr.Error()
		}
		return nil, fmt.Errorf("%w (%s)", errNoAspd, msg)
	}
	return cl, nil
}

const sshExitConnLost = 255

var xferKeepAlive = []string{"-o", "ServerAliveInterval=15", "-o", "ServerAliveCountMax=3"}

// procStream is ssh's stdin/stdout as one stream.
type procStream struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    io.ReadCloser
	stderr tailBuffer
	once   sync.Once
	err    error
}

func (p *procStream) Read(b []byte) (int, error)  { return p.out.Read(b) }
func (p *procStream) Write(b []byte) (int, error) { return p.in.Write(b) }

// Close ends the remote side (stdin EOF) and waits for ssh to exit.
func (p *procStream) Close() error {
	p.once.Do(func() {
		p.in.Close()
		go io.Copy(io.Discard, p.out) // never let ssh block on a full pipe
		p.err = p.cmd.Wait()
	})
	return p.err
}

// tailBuffer keeps the last few KB written to it (ssh's stderr).
type tailBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf.Write(p)
	if t.buf.Len() > 4096 {
		b := t.buf.Bytes()[t.buf.Len()-4096:]
		t.buf.Reset()
		t.buf.Write(b)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.buf.String()
}

// ---- argument parsing ----

// location is one scp-style argument: "server:path" or a local path.
type location struct {
	Remote bool
	Host   string // as written: a saved server, or user@host for scp
	Path   string
}

// parseLocation follows scp: a colon before any slash makes it remote.
// "C:\x" and "C:/x" are local drive paths on Windows.
func parseLocation(s string) location {
	i := strings.IndexByte(s, ':')
	if i <= 0 {
		return location{Path: s}
	}
	host := s[:i]
	if strings.ContainsAny(host, `/\`) {
		return location{Path: s}
	}
	if runtime.GOOS == "windows" && len(host) == 1 && isLetter(host[0]) {
		return location{Path: s}
	}
	return location{Remote: true, Host: host, Path: s[i+1:]}
}

func isLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

type xferFlags struct{ recursive, preserve, quiet bool }

// parseXferFlags reads scp-style leading flags (-r -p -q, combinable, "--"
// ends them). Directories are always copied recursively; -r is accepted for
// scp compatibility, and modes are always kept, so -p only matters for scp.
func parseXferFlags(args []string) (xferFlags, []string, error) {
	var f xferFlags
	for len(args) > 0 {
		a := args[0]
		if a == "--" {
			return f, args[1:], nil
		}
		if len(a) < 2 || a[0] != '-' {
			break
		}
		for _, c := range a[1:] {
			switch c {
			case 'r':
				f.recursive = true
			case 'p':
				f.preserve = true
			case 'q':
				f.quiet = true
			default:
				return f, nil, ErrUsage
			}
		}
		args = args[1:]
	}
	return f, args, nil
}

// scpArgs rebuilds the scp command line for the fallback: always -r, like before.
func (f xferFlags) scpArgs(paths []string) []string {
	a := []string{"-r"}
	if f.preserve {
		a = append(a, "-p")
	}
	if f.quiet {
		a = append(a, "-q")
	}
	return append(append(a, "--"), paths...)
}

// plan is a classified copy: every source on one side, dst on the other.
type plan struct {
	push   bool // local -> remote (else remote -> local)
	server string
	srcs   []string // paths only
	dst    string
}

// classify works out a push or pull from scp-style args. ok is false for
// anything the transfer protocol does not cover (both sides local or remote,
// several servers); cp hands those to scp.
func classify(paths []string) (p plan, ok bool) {
	if len(paths) < 2 {
		return p, false
	}
	dst := parseLocation(paths[len(paths)-1])
	p.dst, p.push = dst.Path, dst.Remote
	if dst.Remote {
		p.server = dst.Host
	}
	for _, s := range paths[:len(paths)-1] {
		l := parseLocation(s)
		if l.Remote == dst.Remote {
			return p, false
		}
		if l.Remote {
			if p.server != "" && p.server != l.Host {
				return p, false
			}
			p.server = l.Host
		}
		p.srcs = append(p.srcs, l.Path)
	}
	return p, true
}

// ---- commands ----

func runXferPush(env *Env, args []string) error {
	f, paths, err := parseXferFlags(args)
	if err != nil {
		return err
	}
	if len(paths) < 2 {
		return ErrUsage
	}
	p, ok := classify(paths)
	if !ok || !p.push {
		return fmt.Errorf("push copies local files to <server>:<path> (use asp cp for other copies)")
	}
	return xfer(env, p, f, f.scpArgs(paths))
}

func runXferPull(env *Env, args []string) error {
	f, paths, err := parseXferFlags(args)
	if err != nil {
		return err
	}
	if len(paths) < 2 {
		return ErrUsage
	}
	p, ok := classify(paths)
	if !ok || p.push {
		return fmt.Errorf("pull copies <server>:<path> to a local path (use asp cp for other copies)")
	}
	return xfer(env, p, f, f.scpArgs(paths))
}

func runXferCp(env *Env, args []string) error {
	f, paths, err := parseXferFlags(args)
	if err != nil {
		return err
	}
	if len(paths) < 2 {
		return ErrUsage
	}
	scpArgs := f.scpArgs(paths)
	p, ok := classify(paths)
	if !ok {
		return execOf(env)("scp", scpArgs)
	}
	if _, err := store(env).Get(p.server); err != nil {
		// Not a saved server (user@host, a ~/.ssh/config alias, ...): scp knows it.
		return execOf(env)("scp", scpArgs)
	}
	return xfer(env, p, f, scpArgs)
}

// xfer runs a classified copy over aspd, reconnecting and resuming when the
// connection drops, or falls back to scp when aspd is not on the server.
func xfer(env *Env, p plan, f xferFlags, scpArgs []string) error {
	if _, err := store(env).Get(p.server); err != nil {
		return fmt.Errorf("%w (see `asp ls`)", err)
	}
	sleep := env.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	prog := &progressLine{w: env.Stderr, now: time.Now}
	job := &transfer.Job{Warn: func(s string) { prog.end(); fmt.Fprintln(env.Stderr, "asp:", s) }}
	if !f.quiet {
		job.Progress = prog.update
	}
	defer prog.end()

	connected := false
	failures := 0
	wait := time.Second
	for {
		cl, err := dialXfer(env, p.server)
		switch {
		case err != nil && errors.Is(err, errNoAspd) && !connected:
			fmt.Fprintf(env.Stderr, "asp: aspd not available on %s, using scp (no resume)\n", p.server)
			return execOf(env)("scp", scpArgs)
		case err != nil && !connected:
			return err // the first connection failing is the user's to fix
		case err == nil:
			connected = true
			if p.push {
				err = job.Push(cl, p.srcs, p.dst)
			} else {
				err = job.Pull(cl, p.srcs, p.dst)
			}
			cl.Close()
			if err == nil || !transfer.IsConnError(err) {
				return err
			}
		}
		prog.end()
		failures++
		if failures > xferMaxRetries {
			return fmt.Errorf("connection lost; gave up after %d tries: %w", xferMaxRetries, err)
		}
		fmt.Fprintf(env.Stderr, "asp: %v; resuming in %s (try %d/%d)\n", err, wait, failures, xferMaxRetries)
		sleep(wait)
		if wait *= 2; wait > xferMaxWait {
			wait = xferMaxWait
		}
	}
}

// progressLine draws one updating status line per file on stderr.
type progressLine struct {
	w         io.Writer
	now       func() time.Time
	name      string
	finished  string
	start     time.Time
	startDone int64
	last      time.Time
	open      bool
}

func (p *progressLine) update(e transfer.Event) {
	final := e.Done >= e.Total
	if final && e.Name == p.finished {
		return
	}
	now := p.now()
	if e.Name != p.name || e.Done < p.startDone {
		p.end()
		p.name, p.start, p.startDone, p.last = e.Name, now, e.Done, time.Time{}
	}
	if !final && now.Sub(p.last) < 100*time.Millisecond {
		return
	}
	p.last = now
	pct := int64(100)
	if e.Total > 0 {
		pct = e.Done * 100 / e.Total
	}
	line := fmt.Sprintf("%s  %3d%%  %s / %s", shortName(e.Name), pct, humanBytes(float64(e.Done)), humanBytes(float64(e.Total)))
	if secs := now.Sub(p.start).Seconds(); secs > 0 {
		line += fmt.Sprintf("  %s/s", humanBytes(float64(e.Done-p.startDone)/secs))
	}
	if e.Resumed > 0 {
		line += "  (resumed at " + humanBytes(float64(e.Resumed)) + ")"
	}
	fmt.Fprintf(p.w, "\r%-72s", line)
	p.open = true
	if final {
		p.end()
		p.finished = e.Name
	}
}

// end finishes the current line, if any.
func (p *progressLine) end() {
	if p.open {
		fmt.Fprintln(p.w)
		p.open = false
	}
}

func shortName(s string) string {
	if r := []rune(s); len(r) > 32 {
		return "..." + string(r[len(r)-29:])
	}
	return s
}

func humanBytes(n float64) string {
	units := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for n >= 1024 && i < len(units)-1 {
		n /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f %s", n, units[i])
	}
	return fmt.Sprintf("%.1f %s", n, units[i])
}

// ---- port forwarding ----

// fwdPortFree checks that the local port can be bound before ssh tries, so a
// busy port is reported once instead of retried as a lost connection.
var fwdPortFree = func(port int) error {
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return err
	}
	return l.Close()
}

var fwdHostRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,252})$`)

func parsePort(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 || strings.HasPrefix(s, "+") {
		return 0, fmt.Errorf("bad port %q", s)
	}
	return n, nil
}

// parseFwdSpec reads "<port>" or "<local>:<remote>".
func parseFwdSpec(s string) (local, remote int, err error) {
	l, r, two := strings.Cut(s, ":")
	if local, err = parsePort(l); err != nil {
		return 0, 0, err
	}
	if !two {
		return local, local, nil
	}
	if remote, err = parsePort(r); err != nil {
		return 0, 0, err
	}
	return local, remote, nil
}

// fwdHost checks --remote-host; it ends up inside an ssh -L spec.
func fwdHost(h string) (string, error) {
	if ip := net.ParseIP(h); ip != nil {
		if ip.To4() == nil {
			return "[" + h + "]", nil
		}
		return h, nil
	}
	if !fwdHostRe.MatchString(h) {
		return "", fmt.Errorf("bad remote host %q", h)
	}
	return h, nil
}

func runXferFwd(env *Env, args []string) error {
	fs := newFlags("fwd")
	remoteHost := fs.String("remote-host", "localhost", "host to reach from the server")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return ErrUsage
	}
	server := pos[0]
	if _, err := store(env).Get(server); err != nil {
		return fmt.Errorf("%w (see `asp ls`)", err)
	}
	local, remote, err := parseFwdSpec(pos[1])
	if err != nil {
		return err
	}
	host, err := fwdHost(*remoteHost)
	if err != nil {
		return err
	}
	if err := fwdPortFree(local); err != nil {
		return fmt.Errorf("local port %d is not free: %w", local, err)
	}
	spec := fmt.Sprintf("%d:%s:%d", local, host, remote)
	if host == "localhost" {
		fmt.Fprintf(env.Stdout, "forwarding localhost:%d -> %s:%d (Ctrl-C to stop)\n", local, server, remote)
	} else {
		fmt.Fprintf(env.Stdout, "forwarding localhost:%d -> %s:%d via %s (Ctrl-C to stop)\n", local, host, remote, server)
	}
	sshArgs := append(append([]string{"-N", "-L", spec}, xferKeepAlive...), "-o", "ExitOnForwardFailure=yes", server)
	return keepForwarding(env, sshArgs)
}

// keepForwarding runs ssh and restarts it with backoff whenever the
// connection drops (exit 255). A forward that stayed up a while resets the
// backoff and the try count.
func keepForwarding(env *Env, sshArgs []string) error {
	run := execOf(env)
	sleep := env.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	failures := 0
	wait := time.Second
	for {
		started := time.Now()
		err := run("ssh", sshArgs)
		var xe *ExitError
		if !errors.As(err, &xe) || xe.Code != sshExitConnLost {
			return err
		}
		if time.Since(started) > time.Minute {
			failures, wait = 0, time.Second
		}
		failures++
		if failures > xferMaxRetries {
			return fmt.Errorf("connection lost; gave up after %d tries", xferMaxRetries)
		}
		fmt.Fprintf(env.Stderr, "asp: forward lost, reconnecting in %s (try %d/%d)\n", wait, failures, xferMaxRetries)
		sleep(wait)
		if wait *= 2; wait > xferMaxWait {
			wait = xferMaxWait
		}
	}
}
