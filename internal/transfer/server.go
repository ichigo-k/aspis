package transfer

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Serve runs the `aspd xfer` side of the protocol on r/w until r reaches EOF.
// It runs as the logged-in user; paths are relative to the working directory
// (the user's home under sshd), "~" and "~/..." are expanded.
// The returned error is only for a broken stream; per-request failures are
// sent back to the client.
func Serve(r io.Reader, w io.Writer) error {
	c := newConn(r, w)
	for {
		t, p, err := c.readFrame()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if t != frameReq {
			return fmt.Errorf("unexpected frame %q", t)
		}
		var req Request
		if err := json.Unmarshal(p, &req); err != nil {
			return fmt.Errorf("bad request: %w", err)
		}
		if err := handle(c, &req); err != nil {
			return err
		}
		if err := c.flush(); err != nil {
			return err
		}
	}
}

// fail is a per-request error to report to the client.
type fail struct{ msg string }

func (f fail) Error() string { return f.msg }

func failf(format string, a ...any) error { return fail{fmt.Sprintf(format, a...)} }

// handle answers one request. It returns only stream errors.
func handle(c *conn, req *Request) error {
	var resp *Response
	var err error
	switch req.Op {
	case opHello:
		resp = &Response{Version: Version, Features: []string{FeatureResume, FeatureSHA256}}
	case opStat:
		resp, err = doStat(req)
	case opHash:
		resp, err = doHash(req)
	case opList:
		resp, err = doList(req)
	case opMkdir:
		resp, err = doMkdir(req)
	case opChmod:
		resp, err = doChmod(req)
	case opWrite:
		return doWrite(c, req)
	case opRead:
		return doRead(c, req)
	default:
		err = failf("unknown operation %q", req.Op)
	}
	if err != nil {
		return sendErr(c, err)
	}
	return c.writeJSON(frameResp, resp)
}

func sendErr(c *conn, err error) error {
	var f fail
	if !errors.As(err, &f) {
		// Plain OS errors are fine to show: they only name the user's own paths.
		f = fail{err.Error()}
	}
	return c.writeJSON(frameResp, &Response{Error: f.msg})
}

func expandHome(p string) (string, error) {
	if p == "" {
		return ".", nil
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, p[1:]), nil
	}
	return p, nil
}

func resolve(req *Request) (string, error) {
	if req.Root == "" {
		return expandHome(req.Path)
	}
	root, err := expandHome(req.Root)
	if err != nil {
		return "", err
	}
	return SafeJoin(root, req.Path)
}

func perm(m fs.FileMode) uint32 { return uint32(m.Perm()) }

func doStat(req *Request) (*Response, error) {
	p, err := resolve(req)
	if err != nil {
		return nil, err
	}
	fi, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return &Response{Stat: &Stat{}}, nil
	}
	if err != nil {
		return nil, err
	}
	name := filepath.Base(p)
	if abs, err := filepath.Abs(p); err == nil {
		name = filepath.Base(abs)
	}
	return &Response{Stat: &Stat{Exists: true, Dir: fi.IsDir(), Size: fi.Size(), Mode: perm(fi.Mode()), Name: name}}, nil
}

// doHash hashes the first N bytes (N<0: all) of a regular file. A missing or
// non-regular file hashes as empty with Size 0.
func doHash(req *Request) (*Response, error) {
	p, err := resolve(req)
	if err != nil {
		return nil, err
	}
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() {
		return &Response{Size: 0, SHA256: hex.EncodeToString(sha256.New().Sum(nil))}, nil
	}
	n, sum, err := hashFile(p, req.N)
	if err != nil {
		return nil, err
	}
	return &Response{Size: n, SHA256: sum}, nil
}

func hashFile(p string, n int64) (int64, string, error) {
	f, err := os.Open(p)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()
	h := sha256.New()
	var r io.Reader = f
	if n >= 0 {
		r = io.LimitReader(f, n)
	}
	got, err := io.Copy(h, r)
	if err != nil {
		return 0, "", err
	}
	return got, hex.EncodeToString(h.Sum(nil)), nil
}

func doList(req *Request) (*Response, error) {
	p, err := resolve(req)
	if err != nil {
		return nil, err
	}
	// The listed directory itself may be a symlink (the user named it); nothing
	// below it is followed.
	root, err := filepath.EvalSymlinks(p)
	if err != nil {
		return nil, err
	}
	var out []Entry
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == root {
			if !d.IsDir() {
				return failf("%s is not a directory", p)
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		e := Entry{Path: filepath.ToSlash(rel)}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			e.Symlink = true
		case d.IsDir():
			e.Dir = true
		case d.Type().IsRegular():
		default:
			return nil // devices, sockets, pipes: not copied
		}
		if !e.Symlink {
			fi, err := d.Info()
			if err != nil {
				return err
			}
			e.Mode = perm(fi.Mode())
			if !e.Dir {
				e.Size = fi.Size()
			}
		}
		out = append(out, e)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &Response{Entries: out}, nil
}

func doMkdir(req *Request) (*Response, error) {
	p, err := resolve(req)
	if err != nil {
		return nil, err
	}
	if fi, err := os.Stat(p); err == nil {
		if !fi.IsDir() {
			return nil, failf("%s exists and is not a directory", p)
		}
		return &Response{}, nil
	}
	if err := os.Mkdir(p, 0o700); err != nil {
		return nil, err
	}
	return &Response{}, nil
}

func doChmod(req *Request) (*Response, error) {
	p, err := resolve(req)
	if err != nil {
		return nil, err
	}
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if fi.Mode()&fs.ModeSymlink != 0 {
		return nil, failf("refusing to chmod symlink %s", p)
	}
	mode := fs.FileMode(req.Mode) & fs.ModePerm
	if req.Mode == 0 {
		mode = defaultMode(fi.IsDir())
	}
	return &Response{}, os.Chmod(p, mode)
}

func defaultMode(dir bool) fs.FileMode {
	if dir {
		return 0o755
	}
	return 0o644
}

// openPartial opens target+PartialSuffix for writing at offset, refusing
// links, and returns a hash already fed with the kept prefix.
func openPartial(target string, offset int64) (*os.File, hash.Hash, error) {
	if fi, err := os.Lstat(target); err == nil && fi.IsDir() {
		return nil, nil, failf("%s is a directory", target)
	}
	part := target + PartialSuffix
	if fi, err := os.Lstat(part); err == nil && !fi.Mode().IsRegular() {
		if err := os.Remove(part); err != nil {
			return nil, nil, err
		}
	}
	f, err := os.OpenFile(part, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, nil, err
	}
	h := sha256.New()
	fi, err := f.Stat()
	if err == nil && fi.Size() < offset {
		err = failf("partial file is shorter than the resume offset")
	}
	if err == nil {
		err = f.Truncate(offset)
	}
	if err == nil {
		_, err = io.CopyN(h, f, offset)
	}
	if err == nil {
		_, err = f.Seek(offset, io.SeekStart)
	}
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return f, h, nil
}

// finishPartial verifies the received file and moves it into place.
func finishPartial(f *os.File, h hash.Hash, target string, end End, mode fs.FileMode) error {
	part := target + PartialSuffix
	fi, err := f.Stat()
	if err != nil {
		f.Close()
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); fi.Size() != end.Size || got != end.SHA256 {
		f.Close()
		os.Remove(part)
		return failf("checksum mismatch for %s; partial removed, retry to start over", target)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(part, mode); err != nil {
		return err
	}
	return os.Rename(part, target)
}

// receive reads data frames into f until the end frame. Local write errors are
// remembered (the stream is drained to stay in sync); stream errors return.
func receive(c *conn, f io.Writer, h hash.Hash, onData func(n int)) (end End, writeErr, streamErr error) {
	for {
		t, p, err := c.readFrame()
		if err != nil {
			if err == io.EOF {
				err = io.ErrUnexpectedEOF
			}
			return end, writeErr, err
		}
		switch t {
		case frameData:
			if writeErr == nil {
				if _, err := f.Write(p); err != nil {
					writeErr = err
				}
				h.Write(p)
				if onData != nil {
					onData(len(p))
				}
			}
		case frameEnd:
			if err := json.Unmarshal(p, &end); err != nil {
				return end, writeErr, fmt.Errorf("bad end frame: %w", err)
			}
			return end, writeErr, nil
		case frameResp:
			var r Response
			if json.Unmarshal(p, &r) == nil && r.Error != "" {
				return end, &RemoteError{r.Error}, nil
			}
			return end, writeErr, fmt.Errorf("unexpected response frame")
		default:
			return end, writeErr, fmt.Errorf("unexpected frame %q", t)
		}
	}
}

func doWrite(c *conn, req *Request) error {
	target, err := resolve(req)
	if err != nil {
		return sendErr(c, err)
	}
	f, h, err := openPartial(target, req.Offset)
	if err != nil {
		return sendErr(c, err)
	}
	if err := c.writeJSON(frameResp, &Response{}); err != nil {
		f.Close()
		return err
	}
	if err := c.flush(); err != nil {
		f.Close()
		return err
	}
	end, werr, serr := receive(c, f, h, nil)
	if serr != nil {
		f.Close() // keep the partial for a resume
		return serr
	}
	if werr != nil {
		f.Close()
		return sendErr(c, werr)
	}
	mode := fs.FileMode(req.Mode) & fs.ModePerm
	if req.Mode == 0 {
		mode = defaultMode(false)
	}
	if err := finishPartial(f, h, target, end, mode); err != nil {
		return sendErr(c, err)
	}
	return c.writeJSON(frameResp, &Response{})
}

func doRead(c *conn, req *Request) error {
	p, err := resolve(req)
	if err != nil {
		return sendErr(c, err)
	}
	f, err := os.Open(p)
	if err != nil {
		return sendErr(c, err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err == nil && !fi.Mode().IsRegular() {
		err = failf("%s is not a regular file", p)
	}
	if err == nil && req.Offset > fi.Size() {
		err = failf("resume offset is past the end of %s", p)
	}
	h := sha256.New()
	if err == nil {
		_, err = io.CopyN(h, f, req.Offset)
	}
	if err != nil {
		return sendErr(c, err)
	}
	if err := c.writeJSON(frameResp, &Response{Size: fi.Size(), Mode: perm(fi.Mode())}); err != nil {
		return err
	}
	return send(c, f, h, req.Offset)
}

var chunkPool = sync.Pool{New: func() any { b := make([]byte, ChunkSize); return &b }}

// send streams r as data frames followed by an end frame (or an error
// response if reading fails). base is the size of the already-hashed prefix.
func send(c *conn, r io.Reader, h hash.Hash, base int64) error {
	return sendWith(c, r, h, base, nil)
}

func sendWith(c *conn, r io.Reader, h hash.Hash, base int64, onData func(int)) error {
	bp := chunkPool.Get().(*[]byte)
	defer chunkPool.Put(bp)
	buf := *bp
	total := base
	for {
		n, err := io.ReadFull(r, buf)
		if n > 0 {
			h.Write(buf[:n])
			total += int64(n)
			if werr := c.writeFrame(frameData, buf[:n]); werr != nil {
				return werr
			}
			if onData != nil {
				onData(n)
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			break
		}
		if err != nil {
			if werr := c.writeJSON(frameResp, &Response{Error: err.Error()}); werr != nil {
				return werr
			}
			return c.flush()
		}
	}
	if err := c.writeJSON(frameEnd, &End{Size: total, SHA256: hex.EncodeToString(h.Sum(nil))}); err != nil {
		return err
	}
	return c.flush()
}
