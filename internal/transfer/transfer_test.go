package transfer

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var errCut = errors.New("cut")

// cutStream drops the connection after the client has written wLeft bytes or
// read rLeft bytes (-1: no limit), like a network that dies mid-transfer.
type cutStream struct {
	rw           io.ReadWriteCloser
	wLeft, rLeft int64
}

func (c *cutStream) Write(p []byte) (int, error) {
	if c.wLeft >= 0 && int64(len(p)) > c.wLeft {
		n, _ := c.rw.Write(p[:c.wLeft])
		c.wLeft = 0
		c.rw.Close()
		return n, errCut
	}
	if c.wLeft >= 0 {
		c.wLeft -= int64(len(p))
	}
	return c.rw.Write(p)
}

func (c *cutStream) Read(p []byte) (int, error) {
	if c.rLeft == 0 {
		c.rw.Close()
		return 0, errCut
	}
	if c.rLeft > 0 && int64(len(p)) > c.rLeft {
		p = p[:c.rLeft]
	}
	n, err := c.rw.Read(p)
	if c.rLeft > 0 {
		c.rLeft -= int64(n)
	}
	return n, err
}

func (c *cutStream) Close() error { return c.rw.Close() }

func client(t *testing.T, rw io.ReadWriteCloser) *Client {
	t.Helper()
	cl := NewClient(rw)
	if err := cl.Hello(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cl.Close() })
	return cl
}

func randomFile(t *testing.T, p string, n int) []byte {
	t.Helper()
	b := make([]byte, n)
	rand.Read(b)
	if err := os.WriteFile(p, b, 0o640); err != nil {
		t.Fatal(err)
	}
	return b
}

func sameFile(t *testing.T, p string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s: content differs (%d vs %d bytes)", p, len(got), len(want))
	}
	if _, err := os.Stat(p + PartialSuffix); !os.IsNotExist(err) {
		t.Fatalf("partial left behind: %v", err)
	}
}

func TestPushResumesAfterCut(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src.bin"), filepath.Join(dir, "dst.bin")
	data := randomFile(t, src, 3*ChunkSize+1234)

	cut := &cutStream{rw: Loopback(), wLeft: ChunkSize + ChunkSize/2, rLeft: -1}
	cl := NewClient(cut)
	if err := cl.Hello(); err != nil {
		t.Fatal(err)
	}
	err := (&Job{}).Push(cl, []string{src}, dst)
	if !IsConnError(err) {
		t.Fatalf("want ConnError, got %v", err)
	}
	cl.Close()
	fi, err := os.Stat(dst + PartialSuffix)
	if err != nil || fi.Size() == 0 {
		t.Fatalf("no partial after cut: %v", err)
	}

	j := &Job{}
	if err := j.Push(client(t, Loopback()), []string{src}, dst); err != nil {
		t.Fatal(err)
	}
	if j.Resumed != fi.Size() {
		t.Fatalf("resumed %d, partial was %d", j.Resumed, fi.Size())
	}
	sameFile(t, dst, data)
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(dst); fi.Mode().Perm() != 0o640 {
			t.Fatalf("mode = %v", fi.Mode())
		}
	}
}

func TestPullResumesAfterCut(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src.bin"), filepath.Join(dir, "dst.bin")
	data := randomFile(t, src, 4*ChunkSize)

	cut := &cutStream{rw: Loopback(), wLeft: -1, rLeft: 2*ChunkSize + 100}
	cl := NewClient(cut)
	if err := cl.Hello(); err != nil {
		t.Fatal(err)
	}
	if err := (&Job{}).Pull(cl, []string{src}, dst); !IsConnError(err) {
		t.Fatalf("want ConnError, got %v", err)
	}
	cl.Close()
	fi, err := os.Stat(dst + PartialSuffix)
	if err != nil || fi.Size() == 0 {
		t.Fatalf("no partial after cut: %v", err)
	}
	j := &Job{}
	if err := j.Pull(client(t, Loopback()), []string{src}, dst); err != nil {
		t.Fatal(err)
	}
	if j.Resumed != fi.Size() {
		t.Fatalf("resumed %d, partial was %d", j.Resumed, fi.Size())
	}
	sameFile(t, dst, data)
}

func TestCorruptPartialRestarts(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	data := randomFile(t, src, ChunkSize+7)

	for _, dir2 := range []string{"push", "pull"} {
		dst := filepath.Join(dir, dir2+".bin")
		// A partial whose content does not match the source prefix.
		os.WriteFile(dst+PartialSuffix, bytes.Repeat([]byte{'x'}, 1000), 0o600)
		j := &Job{}
		var err error
		if dir2 == "push" {
			err = j.Push(client(t, Loopback()), []string{src}, dst)
		} else {
			err = j.Pull(client(t, Loopback()), []string{src}, dst)
		}
		if err != nil {
			t.Fatal(dir2, err)
		}
		if j.Resumed != 0 {
			t.Fatalf("%s resumed %d bytes from a corrupt partial", dir2, j.Resumed)
		}
		sameFile(t, dst, data)
	}
}

func TestLongerPartialRestarts(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	data := randomFile(t, src, 100)
	os.WriteFile(dst+PartialSuffix, append(append([]byte{}, data...), "extra"...), 0o600)
	j := &Job{}
	if err := j.Push(client(t, Loopback()), []string{src}, dst); err != nil {
		t.Fatal(err)
	}
	if j.Resumed != 0 {
		t.Fatal("resumed from an over-long partial")
	}
	sameFile(t, dst, data)
}

func TestRecursiveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "tree")
	os.MkdirAll(filepath.Join(src, "a", "b"), 0o750)
	os.MkdirAll(filepath.Join(src, "empty"), 0o700)
	files := map[string][]byte{}
	for _, rel := range []string{"top.txt", "a/one", "a/b/two", "a/b/zero"} {
		n := len(rel) * 1000
		if strings.HasSuffix(rel, "zero") {
			n = 0
		}
		files[rel] = randomFile(t, filepath.Join(src, filepath.FromSlash(rel)), n)
	}
	if runtime.GOOS != "windows" {
		os.Chmod(filepath.Join(src, "a", "one"), 0o755)
	}

	// Push into an existing directory: lands at remote/tree.
	remote := filepath.Join(dir, "remote")
	os.Mkdir(remote, 0o755)
	if err := (&Job{}).Push(client(t, Loopback()), []string{src}, remote); err != nil {
		t.Fatal(err)
	}
	for rel, b := range files {
		sameFile(t, filepath.Join(remote, "tree", filepath.FromSlash(rel)), b)
	}
	if fi, err := os.Stat(filepath.Join(remote, "tree", "empty")); err != nil || !fi.IsDir() {
		t.Fatal("empty dir not copied")
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(filepath.Join(remote, "tree", "a", "one"))
		if fi.Mode().Perm() != 0o755 {
			t.Fatalf("mode not kept: %v", fi.Mode())
		}
		fi, _ = os.Stat(filepath.Join(remote, "tree", "a"))
		if fi.Mode().Perm() != 0o750 {
			t.Fatalf("dir mode not kept: %v", fi.Mode())
		}
	}

	// Pull to a new name: the directory becomes back.
	back := filepath.Join(dir, "back")
	if err := (&Job{}).Pull(client(t, Loopback()), []string{filepath.Join(remote, "tree")}, back); err != nil {
		t.Fatal(err)
	}
	for rel, b := range files {
		sameFile(t, filepath.Join(back, filepath.FromSlash(rel)), b)
	}
}

func TestMultipleSourcesNeedDirectory(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	randomFile(t, a, 10)
	randomFile(t, b, 10)
	err := (&Job{}).Push(client(t, Loopback()), []string{a, b}, filepath.Join(dir, "nope"))
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("err = %v", err)
	}
}

func TestSafeJoin(t *testing.T) {
	root := t.TempDir()
	for _, bad := range []string{"", "/etc/passwd", "../x", "a/../../x", "a/./b", "a//b", "..", ".", "a/"} {
		if _, err := SafeJoin(root, bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if runtime.GOOS == "windows" {
		for _, bad := range []string{`..\x`, `C:\x`, `a\..\..\x`, "C:x"} {
			if _, err := SafeJoin(root, bad); err == nil {
				t.Errorf("accepted %q", bad)
			}
		}
	}
	p, err := SafeJoin(root, "a/b.txt")
	if err != nil || p != filepath.Join(root, "a", "b.txt") {
		t.Fatalf("%q %v", p, err)
	}

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("cannot create symlinks here:", err)
	}
	if _, err := SafeJoin(root, "link/x"); err == nil {
		t.Fatal("followed a symlink out of the destination")
	}
	if _, err := SafeJoin(root, "link"); err == nil {
		t.Fatal("accepted a symlink as the target")
	}
}

// evilServer answers like aspd but lists entries that try to escape.
func evilServer(entries []Entry) io.ReadWriteCloser {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	go func() {
		c := newConn(c2sR, s2cW)
		for {
			_, p, err := c.readFrame()
			if err != nil {
				s2cW.CloseWithError(err)
				return
			}
			var req struct{ Op string }
			_ = json.Unmarshal(p, &req)
			var resp Response
			switch req.Op {
			case opHello:
				resp.Version = Version
			case opStat:
				resp.Stat = &Stat{Exists: true, Dir: true, Name: "d"}
			case opList:
				resp.Entries = entries
			default:
				resp.Error = "no"
			}
			c.writeJSON(frameResp, &resp)
			c.flush()
		}
	}()
	return &loopback{r: s2cR, w: c2sW, done: closedChan()}
}

func closedChan() chan struct{} { c := make(chan struct{}); close(c); return c }

func TestPullRejectsEscapingEntries(t *testing.T) {
	for _, e := range []Entry{{Path: "../escape"}, {Path: "/abs"}, {Path: "a/../../x", Dir: true}} {
		dst := filepath.Join(t.TempDir(), "out")
		err := (&Job{}).Pull(client(t, evilServer([]Entry{e})), []string{"d"}, dst)
		if err == nil || !strings.Contains(err.Error(), "unsafe path") {
			t.Fatalf("%q: err = %v", e.Path, err)
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(dst), "escape")); err == nil {
			t.Fatal("file written outside destination")
		}
	}
}

func TestServerRootConfinement(t *testing.T) {
	dir := t.TempDir()
	cl := client(t, Loopback())
	if err := cl.Mkdir(Target{Root: dir, Path: "../evil"}); err == nil {
		t.Fatal("server accepted ../ under a root")
	}
	if _, err := cl.Upload(os.Args[0], Target{Root: dir, Path: "a/../../x"}, 0, nil); err == nil {
		t.Fatal("server accepted escaping write")
	}
}
