package session

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// realShellRoundTrip runs a real shell on a real PTY (or ConPTY) behind a real
// unix socket: run a command, see its output, detach, reattach and see the
// screen again, then exit with code 5 and see the socket removed.
//
// show is a command whose output contains want but whose echoed text does not
// (it does arithmetic), so the check cannot pass on the echo alone.
func realShellRoundTrip(t *testing.T, dir, show, want, eol string) {
	t.Helper()
	term, err := StartPTY(100, 30)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := listenIn(dir, "real")
	if err != nil {
		t.Fatal(err)
	}
	host := NewHost("real", "tester", term)
	code := make(chan int, 1)
	go func() { c, _ := host.Run(context.Background(), ln); code <- c }()
	t.Cleanup(func() { _ = term.Close() })

	attach := func() (*io.PipeWriter, *syncBuf, chan attachResult) {
		conn, err := dialIn(dir, "real")
		if err != nil {
			t.Fatal(err)
		}
		inR, inW := io.Pipe()
		out := &syncBuf{}
		res := make(chan attachResult, 1)
		go func() {
			o, c, err := Attach(context.Background(), conn, inR, out, AttachOptions{Hello: Hello{Cols: 100, Rows: 30}, Detach: true})
			res <- attachResult{o, c, err}
		}()
		return inW, out, res
	}
	waitFor := func(what string, ok func() bool) {
		t.Helper()
		for i := 0; i < 500; i++ { // shells such as PowerShell take a while to start
			if ok() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %s", what)
	}

	in, out, res := attach()
	time.Sleep(500 * time.Millisecond) // let the shell reach its prompt
	_, _ = in.Write([]byte(show + eol))
	waitFor("command output", func() bool { return strings.Contains(out.String(), want) })

	_, _ = in.Write([]byte{0x02, 'd'})
	select {
	case r := <-res:
		if r.out != Detached {
			t.Fatalf("outcome = %v", r.out)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("detach did not finish")
	}

	in2, out2, res2 := attach()
	waitFor("screen after reattach", func() bool { return strings.Contains(out2.String(), want) })
	_, _ = in2.Write([]byte("exit 5" + eol))
	select {
	case r := <-res2:
		if r.out != Exited || r.code != 5 {
			t.Fatalf("result = %+v", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("exit did not finish")
	}
	select {
	case c := <-code:
		if c != 5 {
			t.Fatalf("host exit code = %d", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("host did not stop")
	}
	if _, err := os.Stat(filepath.Join(dir, "real.sock")); err == nil {
		t.Fatal("socket file left behind")
	}
}
