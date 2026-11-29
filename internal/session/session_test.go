package session

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---- test doubles ----

type fakeTerm struct {
	outR *io.PipeReader
	outW *io.PipeWriter

	mu      sync.Mutex
	written bytes.Buffer
	cols    uint16
	rows    uint16

	done chan struct{}
	code int
	once sync.Once
}

func newFakeTerm() *fakeTerm {
	r, w := io.Pipe()
	return &fakeTerm{outR: r, outW: w, done: make(chan struct{})}
}

func (f *fakeTerm) Read(p []byte) (int, error) { return f.outR.Read(p) }
func (f *fakeTerm) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.written.Write(p)
}
func (f *fakeTerm) Close() error { f.exit(0); return nil }
func (f *fakeTerm) Resize(c, r uint16) error {
	f.mu.Lock()
	f.cols, f.rows = c, r
	f.mu.Unlock()
	return nil
}
func (f *fakeTerm) Wait() (int, error) { <-f.done; return f.code, nil }

// exit ends the fake shell with code (first call wins).
func (f *fakeTerm) exit(code int) {
	f.once.Do(func() {
		f.code = code
		close(f.done)
		f.outW.Close()
	})
}
func (f *fakeTerm) typed() string { f.mu.Lock(); defer f.mu.Unlock(); return f.written.String() }
func (f *fakeTerm) size() (uint16, uint16) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cols, f.rows
}
func (f *fakeTerm) print(s string) { _, _ = f.outW.Write([]byte(s)) }

// memListener hands out in-memory connections, so tests need no sockets.
type memListener struct {
	ch   chan net.Conn
	done chan struct{}
	once sync.Once
}

func newMemListener() *memListener {
	return &memListener{ch: make(chan net.Conn), done: make(chan struct{})}
}
func (l *memListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *memListener) Close() error   { l.once.Do(func() { close(l.done) }); return nil }
func (l *memListener) Addr() net.Addr { return &net.UnixAddr{Name: "mem", Net: "unix"} }
func (l *memListener) dial() net.Conn {
	c1, c2 := net.Pipe()
	select {
	case l.ch <- c2:
	case <-l.done:
	}
	return c1
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

type rig struct {
	t    *testing.T
	term *fakeTerm
	ln   *memListener
	host *Host
	code chan int
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, term: newFakeTerm(), ln: newMemListener(), code: make(chan int, 1)}
	r.host = NewHost("work", "alice", r.term)
	go func() {
		c, _ := r.host.Run(context.Background(), r.ln)
		r.code <- c
	}()
	t.Cleanup(func() { r.term.exit(0) })
	return r
}

// waitAttached blocks until n clients are registered with the host.
func (r *rig) waitAttached(n int) {
	r.t.Helper()
	eventually(r.t, "clients to attach", func() bool {
		in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
		return err == nil && in.Attached == n
	})
}

// attach starts an Attach and returns its stdin writer, its output, and a result channel.
type attachment struct {
	in  *io.PipeWriter
	out *syncBuf
	res chan attachResult
}
type attachResult struct {
	out  Outcome
	code int
	err  error
}

func (r *rig) attach(h Hello) *attachment {
	inR, inW := io.Pipe()
	a := &attachment{in: inW, out: &syncBuf{}, res: make(chan attachResult, 1)}
	conn := r.ln.dial()
	go func() {
		o, c, err := Attach(context.Background(), conn, inR, a.out, AttachOptions{Hello: h, Detach: !h.Guest})
		a.res <- attachResult{o, c, err}
	}()
	return a
}

func (a *attachment) result(t *testing.T) attachResult {
	t.Helper()
	select {
	case r := <-a.res:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("attach did not finish")
		return attachResult{}
	}
}

// ---- tests ----

func TestFrameRoundTripAndLimit(t *testing.T) {
	var b bytes.Buffer
	if err := writeFrame(&b, frame{fData, []byte("abc")}); err != nil {
		t.Fatal(err)
	}
	f, err := readFrame(&b)
	if err != nil || f.typ != fData || string(f.data) != "abc" {
		t.Fatalf("%+v %v", f, err)
	}
	big := bytes.NewReader([]byte{fData, 0xFF, 0xFF, 0xFF, 0xFF})
	if _, err := readFrame(big); err == nil {
		t.Fatal("accepted a 4 GB frame")
	}
}

func TestRingKeepsRecentOutput(t *testing.T) {
	r := ring{max: 10}
	r.write([]byte("0123456789"))
	r.write([]byte("abcdefghij"))
	r.write([]byte("KLM"))
	if got := string(r.snapshot()); got != "defghijKLM" {
		t.Fatalf("snapshot = %q", got)
	}
	r2 := ring{max: 4}
	r2.write([]byte("a\xc3\xa9bcd")) // "ébcd": must not start mid-character
	if got := r2.snapshot(); len(got) > 0 && got[0]&0xC0 == 0x80 {
		t.Fatalf("starts inside a character: %q", got)
	}
}

func TestDetachFilter(t *testing.T) {
	var d detachFilter
	if out, det := d.feed([]byte("ab")); string(out) != "ab" || det {
		t.Fatalf("%q %v", out, det)
	}
	if out, det := d.feed([]byte{0x02, 'd'}); len(out) != 0 || !det {
		t.Fatalf("%q %v", out, det)
	}
	d = detachFilter{}
	if out, det := d.feed([]byte{0x02, 0x02, 'x'}); string(out) != "\x02x" || det {
		t.Fatalf("double prefix: %q %v", out, det)
	}
	d = detachFilter{}
	if out, det := d.feed([]byte{0x02, 'q'}); string(out) != "\x02q" || det {
		t.Fatalf("other key: %q %v", out, det)
	}
	d = detachFilter{} // sequence split across two reads
	if out, det := d.feed([]byte{'a', 0x02}); string(out) != "a" || det {
		t.Fatalf("split 1: %q %v", out, det)
	}
	if _, det := d.feed([]byte{'d'}); !det {
		t.Fatal("split 2: did not detach")
	}
}

func TestAttachRelaysInputAndOutput(t *testing.T) {
	r := newRig(t)
	a := r.attach(Hello{Cols: 100, Rows: 30})
	_, _ = a.in.Write([]byte("ls\r"))
	eventually(t, "input to reach the shell", func() bool { return r.term.typed() == "ls\r" })
	r.term.print("file.txt\r\n")
	eventually(t, "output to reach the client", func() bool { return strings.Contains(a.out.String(), "file.txt") })
	if c, rw := r.term.size(); c != 100 || rw != 30 {
		t.Fatalf("size = %dx%d", c, rw)
	}
}

func TestDetachKeepsSessionAndNewAttachSeesScreen(t *testing.T) {
	r := newRig(t)
	a := r.attach(Hello{})
	r.term.print("prompt$ ")
	eventually(t, "output", func() bool { return strings.Contains(a.out.String(), "prompt$") })
	_, _ = a.in.Write([]byte{0x02, 'd'})
	if res := a.result(t); res.out != Detached {
		t.Fatalf("outcome = %v", res.out)
	}
	if r.term.typed() != "" {
		t.Fatalf("detach keys reached the shell: %q", r.term.typed())
	}

	r.term.print("while away\r\n")
	b := r.attach(Hello{})
	eventually(t, "scrollback replay", func() bool {
		s := b.out.String()
		return strings.Contains(s, "prompt$") && strings.Contains(s, "while away")
	})
}

func TestShellExitReachesClientsWithCode(t *testing.T) {
	r := newRig(t)
	a := r.attach(Hello{})
	r.term.print("bye\r\n")
	eventually(t, "output", func() bool { return strings.Contains(a.out.String(), "bye") })
	r.term.exit(3)
	if res := a.result(t); res.out != Exited || res.code != 3 {
		t.Fatalf("result = %+v", res)
	}
	select {
	case c := <-r.code:
		if c != 3 {
			t.Fatalf("Run returned %d", c)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not return")
	}
}

func TestInputClosedLeavesSessionRunning(t *testing.T) {
	r := newRig(t)
	a := r.attach(Hello{})
	_ = a.in.Close() // like ssh dropping
	if res := a.result(t); res.out != Lost {
		t.Fatalf("outcome = %v", res.out)
	}
	b := r.attach(Hello{})
	_, _ = b.in.Write([]byte("still here"))
	eventually(t, "session alive", func() bool { return r.term.typed() == "still here" })
}

func TestReadOnlyGuestCannotType(t *testing.T) {
	r := newRig(t)
	r.term.print("secret before sharing\r\n")
	g := r.attach(Hello{Guest: true, Name: "bob", ReadOnly: true})
	r.waitAttached(1)
	_, _ = g.in.Write([]byte("rm -rf /\r"))
	r.term.print("live output\r\n")
	eventually(t, "live output", func() bool { return strings.Contains(g.out.String(), "live output") })
	if strings.Contains(g.out.String(), "secret before sharing") {
		t.Fatal("guest saw output from before it joined")
	}
	if r.term.typed() != "" {
		t.Fatalf("read-only guest typed: %q", r.term.typed())
	}
}

func TestGuestCommandsAreAttributed(t *testing.T) {
	r := newRig(t)
	owner := r.attach(Hello{})
	conn := r.ln.dial()
	defer conn.Close()
	if err := writeFrame(conn, jsonFrame(fHello, Hello{Guest: true, Name: "bob"})); err != nil {
		t.Fatal(err)
	}
	// drain what the host sends to the guest, remember Command frames
	cmds := make(chan string, 4)
	go func() {
		for {
			f, err := readFrame(conn)
			if err != nil {
				return
			}
			if f.typ == fCommand {
				cmds <- string(f.data)
			}
		}
	}()
	if err := writeFrame(conn, frame{fData, []byte("ls -la\r")}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-cmds:
		if got != "bob ran: ls -la" {
			t.Fatalf("command frame = %q", got)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no command frame")
	}
	eventually(t, "owner sees attribution", func() bool { return strings.Contains(owner.out.String(), "bob ran: ls -la") })
	if r.term.typed() != "ls -la\r" {
		t.Fatalf("shell got %q", r.term.typed())
	}
}

func TestGuestLineEditingIsFlagged(t *testing.T) {
	r := newRig(t)
	owner := r.attach(Hello{})
	g := r.attach(Hello{Guest: true, Name: "bob"})
	// "ec", Tab, Up-arrow: the line the shell runs is not what was typed
	_, _ = g.in.Write([]byte("ec\t\x1b[A\r"))
	eventually(t, "flagged line", func() bool { return strings.Contains(owner.out.String(), "line was edited") })
	if strings.Contains(owner.out.String(), "[A") {
		t.Fatalf("escape sequence leaked into the attribution: %q", owner.out.String())
	}
}

func TestGuestCannotInjectEscapesIntoAttribution(t *testing.T) {
	r := newRig(t)
	owner := r.attach(Hello{})
	g := r.attach(Hello{Guest: true, Name: "bob"})
	_, _ = g.in.Write([]byte("echo \xc2\x9b2J hi\r")) // 8-bit CSI
	eventually(t, "attribution", func() bool { return strings.Contains(owner.out.String(), "bob ran: echo") })
	if strings.Contains(owner.out.String(), "\xc2\x9b") {
		t.Fatal("control character reached the owner's terminal")
	}
}

func TestGuestCannotResizeOwnersTerminal(t *testing.T) {
	r := newRig(t)
	_ = r.attach(Hello{Cols: 120, Rows: 40})
	eventually(t, "owner size", func() bool { c, _ := r.term.size(); return c == 120 })
	_ = r.attach(Hello{Guest: true, Name: "bob", Cols: 10, Rows: 5})
	time.Sleep(50 * time.Millisecond)
	if c, rw := r.term.size(); c != 120 || rw != 40 {
		t.Fatalf("size changed to %dx%d", c, rw)
	}
}

func TestKickRemovesGuestOnly(t *testing.T) {
	r := newRig(t)
	owner := r.attach(Hello{})
	g := r.attach(Hello{Guest: true, Name: "bob"})
	eventually(t, "guest listed", func() bool {
		in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
		return err == nil && len(in.Guests) == 1 && in.Attached == 2
	})
	if _, err := Request(r.ln.dial(), Hello{Mode: ModeKick, Target: "bob"}); err != nil {
		t.Fatal(err)
	}
	if res := g.result(t); res.out != Kicked {
		t.Fatalf("guest outcome = %v", res.out)
	}
	select {
	case res := <-owner.res:
		t.Fatalf("owner was disconnected: %+v", res)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestBadGuestNameRefused(t *testing.T) {
	r := newRig(t)
	g := r.attach(Hello{Guest: true, Name: "bob; rm -rf"})
	if res := g.result(t); res.err == nil {
		t.Fatalf("accepted: %+v", res)
	}
}

func TestKillEndsSession(t *testing.T) {
	r := newRig(t)
	a := r.attach(Hello{})
	r.waitAttached(1)
	if _, err := Request(r.ln.dial(), Hello{Mode: ModeKill}); err != nil {
		t.Fatal(err)
	}
	if res := a.result(t); res.out != Exited {
		t.Fatalf("outcome = %v", res.out)
	}
}

func TestStuckClientDoesNotBlockOthers(t *testing.T) {
	old := slowGrace
	slowGrace = 100 * time.Millisecond
	t.Cleanup(func() { slowGrace = old })
	r := newRig(t)
	stuck := r.ln.dial() // never reads anything after hello
	defer stuck.Close()
	if err := writeFrame(stuck, jsonFrame(fHello, Hello{})); err != nil {
		t.Fatal(err)
	}
	live := r.attach(Hello{})
	eventually(t, "both attached", func() bool {
		in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
		return err == nil && in.Attached == 2
	})
	const n = 1000
	go func() {
		for i := 0; i < n; i++ {
			r.term.print("line\n")
		}
		r.term.print("END\n")
	}()
	eventually(t, "live client to get everything", func() bool { return strings.Contains(live.out.String(), "END") })
	eventually(t, "stuck client dropped", func() bool {
		in, err := Request(r.ln.dial(), Hello{Mode: ModeInfo})
		return err == nil && in.Attached == 1
	})
}

func TestExitFrameCode(t *testing.T) {
	r := newRig(t)
	conn := r.ln.dial()
	defer conn.Close()
	_ = writeFrame(conn, jsonFrame(fHello, Hello{}))
	r.waitAttached(1)
	r.term.exit(7)
	for {
		f, err := readFrame(conn)
		if err != nil {
			t.Fatal("no exit frame")
		}
		if f.typ == fExit {
			if got := int32(binary.BigEndian.Uint32(f.data)); got != 7 {
				t.Fatalf("code = %d", got)
			}
			return
		}
	}
}

func TestValidName(t *testing.T) {
	for _, ok := range []string{"work", "a.b-c_1", "A"} {
		if ValidName(ok) != nil {
			t.Errorf("rejected %q", ok)
		}
	}
	for _, bad := range []string{"", "-x", ".hidden", "a b", "a/b", "a;b", "$(id)", strings.Repeat("x", 65)} {
		if ValidName(bad) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

// `aspd detach` (ModeDetach) drops the owner's attachment, keeps guests
// attached and keeps the shell running.
func TestDetachRequestKeepsSessionAndGuests(t *testing.T) {
	r := newRig(t)
	owner := r.attach(Hello{})
	guest := r.attach(Hello{Guest: true, Name: "bob"})
	r.waitAttached(2)
	if _, err := Request(r.ln.dial(), Hello{Mode: ModeDetach}); err != nil {
		t.Fatal(err)
	}
	if res := owner.result(t); res.out != Detached || res.err != nil {
		t.Fatalf("owner: %+v", res)
	}
	r.waitAttached(1)
	select {
	case res := <-guest.res:
		t.Fatalf("guest was dropped: %+v", res)
	default:
	}
	select {
	case c := <-r.code:
		t.Fatalf("session ended (code %d)", c)
	default:
	}
}
