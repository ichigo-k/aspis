package cli

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"aspis/internal/sshx"
	"aspis/internal/transfer"
)

// No test may run real ssh or bind real ports: by default the server "has no
// aspd" (so transfers fall back to scp, which goes through the fake Exec) and
// every local port is free. Tests that need a server install one with fakeXfer.
func init() {
	dialXfer = func(*Env, string) (*transfer.Client, error) { return nil, errNoAspd }
	fwdPortFree = func(int) error { return nil }
}

// fakeXfer makes dialXfer hand out in-process aspd servers; streams[i], when
// set, wraps the i-th connection (to cut it). It counts dials.
func fakeXfer(t *testing.T, streams ...func(io.ReadWriteCloser) io.ReadWriteCloser) *int {
	t.Helper()
	old := dialXfer
	t.Cleanup(func() { dialXfer = old })
	n := 0
	dialXfer = func(env *Env, server string) (*transfer.Client, error) {
		var rw io.ReadWriteCloser = transfer.Loopback()
		if n < len(streams) && streams[n] != nil {
			rw = streams[n](rw)
		}
		n++
		cl := transfer.NewClient(rw)
		if err := cl.Hello(); err != nil {
			cl.Close()
			return nil, err
		}
		return cl, nil
	}
	return &n
}

// cutAfter drops the connection once the client has written n bytes.
func cutAfter(n int64) func(io.ReadWriteCloser) io.ReadWriteCloser {
	return func(rw io.ReadWriteCloser) io.ReadWriteCloser { return &cutWriter{rw, n} }
}

type cutWriter struct {
	io.ReadWriteCloser
	left int64
}

func (c *cutWriter) Write(p []byte) (int, error) {
	if int64(len(p)) > c.left {
		n, _ := c.ReadWriteCloser.Write(p[:c.left])
		c.left = 0
		c.ReadWriteCloser.Close()
		return n, errors.New("network unreachable")
	}
	c.left -= int64(len(p))
	return c.ReadWriteCloser.Write(p)
}

func writeRandom(t *testing.T, p string, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	rand.Read(b)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestXferFallsBackToScp(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"push", "a.txt", "web:/tmp/"}, "-r -- a.txt web:/tmp/"},
		{[]string{"pull", "web:/tmp/a.txt", "."}, "-r -- web:/tmp/a.txt ."},
		{[]string{"cp", "-r", "dir", "web:"}, "-r -- dir web:"},
		{[]string{"cp", "-pq", "web:a", "web:b", "out"}, "-r -p -q -- web:a web:b out"},
		// Not something aspd handles: straight to scp.
		{[]string{"cp", "a", "b"}, "-r -- a b"},
		{[]string{"cp", "web:a", "web:b"}, "-r -- web:a web:b"},
		{[]string{"cp", "a", "me@elsewhere:/x"}, "-r -- a me@elsewhere:/x"},
	}
	for _, c := range cases {
		*calls = nil
		if code, _, errs := runEnv(t, env, c.args...); code != 0 {
			t.Fatalf("%v: %d %q", c.args, code, errs)
		}
		if len(*calls) != 1 || (*calls)[0].prog != "scp" || strings.Join((*calls)[0].args, " ") != c.want {
			t.Fatalf("%v: calls = %+v", c.args, *calls)
		}
	}
}

func TestScpExitCodePassesThrough(t *testing.T) {
	env, _, _ := fakeEnv(t, &ExitError{1})
	if code, _, _ := runEnv(t, env, "push", "a", "web:b"); code != 1 {
		t.Fatalf("code = %d", code)
	}
}

func TestPushPullRequireSavedServer(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	fakeXfer(t)
	for _, args := range [][]string{
		{"push", "a", "nope:/tmp"},
		{"pull", "nope:/tmp/a", "."},
		{"push", "web:a", "b"},    // wrong direction
		{"pull", "a", "web:b"},    // wrong direction
		{"push", "a"},             // too few
		{"cp", "-x", "a", "web:"}, // unknown flag
	} {
		if code, _, _ := runEnv(t, env, args...); code == 0 {
			t.Errorf("%v accepted", args)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("ran %v", *calls)
	}
}

func TestParseLocation(t *testing.T) {
	cases := map[string]location{
		"web:/tmp/x":   {Remote: true, Host: "web", Path: "/tmp/x"},
		"web:":         {Remote: true, Host: "web", Path: ""},
		"u@h:x":        {Remote: true, Host: "u@h", Path: "x"},
		"./a:b":        {Path: "./a:b"},
		"a/b:c":        {Path: "a/b:c"},
		"plain":        {Path: "plain"},
		":odd":         {Path: ":odd"},
		"web:C:\\x\\y": {Remote: true, Host: "web", Path: "C:\\x\\y"},
	}
	if runtime.GOOS == "windows" {
		cases[`C:\Users\x`] = location{Path: `C:\Users\x`}
		cases["c:/x"] = location{Path: "c:/x"}
	}
	for in, want := range cases {
		if got := parseLocation(in); got != want {
			t.Errorf("%q = %+v, want %+v", in, got, want)
		}
	}
}

func TestClassify(t *testing.T) {
	p, ok := classify([]string{"a", "b", "web:/d"})
	if !ok || !p.push || p.server != "web" || p.dst != "/d" || strings.Join(p.srcs, ",") != "a,b" {
		t.Fatalf("%+v %v", p, ok)
	}
	p, ok = classify([]string{"web:x", "web:y", "out"})
	if !ok || p.push || p.server != "web" || p.dst != "out" {
		t.Fatalf("%+v %v", p, ok)
	}
	for _, bad := range [][]string{{"a", "b"}, {"web:a", "db:b", "out"}, {"a", "web:b", "c"}, {"x"}} {
		if _, ok := classify(bad); ok {
			t.Errorf("%v classified", bad)
		}
	}
	f, rest, err := parseXferFlags([]string{"-rp", "-q", "--", "-odd", "web:"})
	if err != nil || !f.recursive || !f.preserve || !f.quiet || strings.Join(rest, " ") != "-odd web:" {
		t.Fatalf("%+v %v %v", f, rest, err)
	}
}

func TestPushResumesAfterDrop(t *testing.T) {
	env, calls, sleeps := fakeEnv(t)
	dials := fakeXfer(t, cutAfter(transfer.ChunkSize+5000))
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "big.bin"), filepath.Join(dir, "copy.bin")
	data := writeRandom(t, src, 3*transfer.ChunkSize+99)

	code, _, errs := runEnv(t, env, "push", src, "web:"+dst)
	if code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if *dials != 2 || len(*sleeps) != 1 || (*sleeps)[0] != time.Second {
		t.Fatalf("dials=%d sleeps=%v", *dials, *sleeps)
	}
	if !strings.Contains(errs, "resuming") || !strings.Contains(errs, "resumed at") {
		t.Fatalf("stderr = %q", errs)
	}
	got, err := os.ReadFile(dst)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("copy differs: %v", err)
	}
	if _, err := os.Stat(dst + transfer.PartialSuffix); !os.IsNotExist(err) {
		t.Fatal("partial left behind")
	}
	if len(*calls) != 0 {
		t.Fatalf("scp ran: %v", *calls)
	}
}

func TestPullAndCpUseAspd(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	fakeXfer(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "remote.txt")
	data := writeRandom(t, src, 5000)
	out := filepath.Join(dir, "out")
	os.Mkdir(out, 0o755)

	if code, _, errs := runEnv(t, env, "pull", "web:"+src, out); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "remote.txt")); !bytes.Equal(b, data) {
		t.Fatal("pull: content differs")
	}
	if code, _, errs := runEnv(t, env, "cp", "-q", src, "web:"+filepath.Join(dir, "up.txt")); code != 0 {
		t.Fatalf("%d %q", code, errs)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "up.txt")); !bytes.Equal(b, data) {
		t.Fatal("cp: content differs")
	}
	if len(*calls) != 0 {
		t.Fatalf("scp ran: %v", *calls)
	}
}

func TestCorruptPartialRestartsViaCLI(t *testing.T) {
	env, _, _ := fakeEnv(t)
	fakeXfer(t)
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	data := writeRandom(t, src, 70000)
	os.WriteFile(dst+transfer.PartialSuffix, []byte("garbage that is not the prefix"), 0o600)
	code, _, errs := runEnv(t, env, "push", src, "web:"+dst)
	if code != 0 || strings.Contains(errs, "resumed at") {
		t.Fatalf("%d %q", code, errs)
	}
	if b, _ := os.ReadFile(dst); !bytes.Equal(b, data) {
		t.Fatal("content differs")
	}
}

func TestTransferGivesUp(t *testing.T) {
	env, _, sleeps := fakeEnv(t)
	cuts := make([]func(io.ReadWriteCloser) io.ReadWriteCloser, 100)
	for i := range cuts {
		cuts[i] = cutAfter(100) // dies right after hello every time
	}
	fakeXfer(t, cuts...)
	dir := t.TempDir()
	src := filepath.Join(dir, "a")
	writeRandom(t, src, 1000)
	code, _, errs := runEnv(t, env, "push", src, "web:"+filepath.Join(dir, "b"))
	if code != 1 || !strings.Contains(errs, "gave up") {
		t.Fatalf("%d %q", code, errs)
	}
	for _, d := range *sleeps {
		if d > xferMaxWait {
			t.Fatalf("backoff %v", d)
		}
	}
}

func TestFwdForms(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	cases := map[string][]string{
		"-N -L 8080:localhost:80 ":    {"web", "8080:80"},
		"-N -L 5432:db.internal:5432": {"web", "5432", "--remote-host", "db.internal"},
		"-N -L 9000:10.0.0.5:22 ":     {"--remote-host=10.0.0.5", "web", "9000:22"},
		"-N -L 9000:[::1]:22 ":        {"web", "9000:22", "--remote-host", "::1"},
	}
	for want, args := range cases {
		*calls = nil
		if code, _, errs := runEnv(t, env, append([]string{"fwd"}, args...)...); code != 0 {
			t.Fatalf("%v: %d %q", args, code, errs)
		}
		a := strings.Join((*calls)[0].args, " ")
		if !strings.HasPrefix(a, strings.TrimSpace(want)) || !strings.HasSuffix(a, " web") ||
			!strings.Contains(a, "ServerAliveInterval=15") || !strings.Contains(a, "ExitOnForwardFailure=yes") {
			t.Fatalf("%v: args = %s", args, a)
		}
	}
}

func TestFwdRejectsBadArguments(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	for _, args := range [][]string{
		{"web"},
		{"web", "1", "2"},
		{"nope", "8080"},
		{"web", "0"},
		{"web", "8080:0"},
		{"web", "1:2:3"},
		{"web", "+80"},
		{"web", "-1"},
		{"web", "80", "--remote-host", "-oProxyCommand=x"},
		{"web", "80", "--remote-host", "a b"},
		{"web", "80", "--remote-host", "h:22"},
		{"web", "80", "--remote-host", ""},
	} {
		if code, _, _ := runEnv(t, env, append([]string{"fwd"}, args...)...); code == 0 {
			t.Errorf("accepted %v", args)
		}
	}
	if len(*calls) != 0 {
		t.Fatalf("ssh ran: %v", *calls)
	}
}

func TestFwdBusyPort(t *testing.T) {
	env, calls, _ := fakeEnv(t)
	old := fwdPortFree
	t.Cleanup(func() { fwdPortFree = old })
	fwdPortFree = func(int) error { return errors.New("address in use") }
	if code, _, errs := runEnv(t, env, "fwd", "web", "8080"); code != 1 || !strings.Contains(errs, "not free") {
		t.Fatalf("%d %q", code, errs)
	}
	if len(*calls) != 0 {
		t.Fatal("ssh ran")
	}
}

func TestFwdReconnects(t *testing.T) {
	env, calls, sleeps := fakeEnv(t, &ExitError{255}, &ExitError{255}, &ExitError{130})
	code, _, errs := runEnv(t, env, "fwd", "web", "8080")
	if code != 130 {
		t.Fatalf("code=%d %q", code, errs)
	}
	if len(*calls) != 3 || len(*sleeps) != 2 || (*sleeps)[1] != 2*time.Second {
		t.Fatalf("calls=%d sleeps=%v", len(*calls), *sleeps)
	}
	for _, c := range *calls {
		if strings.Join(c.args, " ") != strings.Join((*calls)[0].args, " ") {
			t.Fatal("reconnect changed the ssh arguments")
		}
	}
}

// TestHelperSSH is not a test: the dial tests run the test binary itself as
// a stand-in for ssh (see sshViaTestBinary), and this is its main.
func TestHelperSSH(t *testing.T) {
	mode := os.Getenv("ASP_FAKE_SSH")
	if mode == "" {
		t.Skip("helper process only")
	}
	switch mode {
	case "aspd":
		if err := transfer.Serve(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	case "missing":
		os.Stderr.WriteString("bash: line 1: aspd: command not found\n")
		os.Exit(127)
	case "unreachable":
		os.Stderr.WriteString("ssh: connect to host web port 22: Connection refused\n")
		os.Exit(255)
	}
	os.Exit(3)
}

// sshViaTestBinary makes env run this test binary in place of ssh.
func sshViaTestBinary(t *testing.T, env *Env, mode string) {
	t.Setenv("ASP_FAKE_SSH", mode)
	env.SSH = &sshx.OpenSSH{Binary: os.Args[0], ExtraArgs: []string{"-test.run=^TestHelperSSH$", "--"}}
}

// TestSSHDialRealProcess drives the production dialer through a real child
// process and pipes, including the "aspd missing" and "unreachable" cases.
func TestSSHDialRealProcess(t *testing.T) {
	env, _, _ := fakeEnv(t)

	sshViaTestBinary(t, env, "aspd")
	cl, err := sshDialXfer(env, "web")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "a")
	data := writeRandom(t, src, 300000)
	if err := (&transfer.Job{}).Push(cl, []string{src}, filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}
	if err := cl.Close(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "b")); !bytes.Equal(b, data) {
		t.Fatal("content differs")
	}

	sshViaTestBinary(t, env, "missing")
	if _, err := sshDialXfer(env, "web"); !errors.Is(err, errNoAspd) || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing aspd: %v", err)
	}

	sshViaTestBinary(t, env, "unreachable")
	if _, err := sshDialXfer(env, "web"); err == nil || errors.Is(err, errNoAspd) || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("unreachable: %v", err)
	}
}
