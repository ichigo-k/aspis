package transfer

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Event reports progress on one file.
type Event struct {
	Name    string // path as shown to the user
	Done    int64  // bytes present at the destination, resumed prefix included
	Total   int64
	Resumed int64 // bytes skipped thanks to a matching partial
}

// Job copies files and directory trees. It remembers finished files, so when
// a transfer is retried on a new connection after a drop, completed files
// are skipped and the interrupted one resumes from its partial.
type Job struct {
	Progress func(Event)  // optional
	Warn     func(string) // optional: skipped symlinks and the like
	done     map[string]bool
	// Resumed is the total number of bytes not resent thanks to partials.
	Resumed int64
	// Files counts files transferred.
	Files int
}

func (j *Job) warn(format string, a ...any) {
	if j.Warn != nil {
		j.Warn(fmt.Sprintf(format, a...))
	}
}

func (j *Job) seen(key string) bool { return j.done[key] }

func (j *Job) mark(key string) {
	if j.done == nil {
		j.done = map[string]bool{}
	}
	j.done[key] = true
}

// progress adapts a per-file Progress to Events. The first report of a file
// carries the resumed offset.
func (j *Job) progress(name string) Progress {
	first, resumed := true, int64(0)
	return func(done, total int64) {
		if first {
			first, resumed = false, done
		}
		if j.Progress != nil {
			j.Progress(Event{Name: name, Done: done, Total: total, Resumed: resumed})
		}
	}
}

// localMode is what to send as a file's mode. Windows has no Unix modes, so
// the server's defaults (0644/0755) are used instead of a meaningless 0666.
func localMode(m fs.FileMode) uint32 {
	if runtime.GOOS == "windows" {
		return 0
	}
	return uint32(m.Perm())
}

// baseName is the last element of a local path, refusing "", ".", "..", "/".
func baseName(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	b := filepath.Base(abs)
	if b == "." || b == ".." || b == string(filepath.Separator) || strings.HasSuffix(b, ":\\") || b == "" {
		return "", fmt.Errorf("cannot copy %s: no file name", p)
	}
	return b, nil
}

// Push uploads local sources to remote dst. Like cp: if dst is an existing
// directory the sources go inside it, otherwise a single source becomes dst.
func (j *Job) Push(cl *Client, srcs []string, dst string) error {
	st, err := cl.Stat(Target{Path: dst})
	if err != nil {
		return err
	}
	intoDir := st.Exists && st.Dir
	if len(srcs) > 1 && !intoDir {
		return fmt.Errorf("%s is not a directory", dst)
	}
	for _, src := range srcs {
		fi, err := os.Stat(src)
		if err != nil {
			return err
		}
		t := Target{Path: dst}
		if intoDir {
			name, err := baseName(src)
			if err != nil {
				return err
			}
			t = Target{Root: dst, Path: name}
		} else if strings.HasSuffix(dst, "/") && !fi.IsDir() {
			return fmt.Errorf("%s: no such directory", dst)
		}
		if fi.IsDir() {
			err = j.pushDir(cl, src, t, fi.Mode())
		} else {
			err = j.pushFile(cl, src, t, fi.Mode())
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (j *Job) pushFile(cl *Client, local string, t Target, mode fs.FileMode) error {
	key := "push\x00" + local + "\x00" + t.String()
	if j.seen(key) {
		return nil
	}
	got, err := cl.Upload(local, t, localMode(mode), j.progress(local))
	if err != nil {
		return err
	}
	j.Resumed += got
	j.Files++
	j.mark(key)
	return nil
}

func (j *Job) pushDir(cl *Client, src string, root Target, mode fs.FileMode) error {
	if err := cl.Mkdir(root); err != nil {
		return err
	}
	type dirMode struct {
		t    Target
		mode uint32
	}
	dirs := []dirMode{{root, localMode(mode)}}
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == src {
			return nil
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		t := root.Child(filepath.ToSlash(rel))
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			j.warn("skipping symlink %s", p)
			return nil
		case d.IsDir():
			fi, err := d.Info()
			if err != nil {
				return err
			}
			if err := cl.Mkdir(t); err != nil {
				return err
			}
			dirs = append(dirs, dirMode{t, localMode(fi.Mode())})
			return nil
		case d.Type().IsRegular():
			fi, err := d.Info()
			if err != nil {
				return err
			}
			return j.pushFile(cl, p, t, fi.Mode())
		default:
			j.warn("skipping special file %s", p)
			return nil
		}
	})
	if err != nil {
		return err
	}
	// Apply directory modes last, deepest first, so read-only dirs still get filled.
	for i := len(dirs) - 1; i >= 0; i-- {
		if err := cl.Chmod(dirs[i].t, dirs[i].mode); err != nil {
			return err
		}
	}
	return nil
}

// Pull downloads remote sources into local dst, with the same rules as Push.
func (j *Job) Pull(cl *Client, srcs []string, dst string) error {
	intoDir := false
	if fi, err := os.Stat(dst); err == nil && fi.IsDir() {
		intoDir = true
	}
	if len(srcs) > 1 && !intoDir {
		return fmt.Errorf("%s is not a directory", dst)
	}
	for _, src := range srcs {
		st, err := cl.Stat(Target{Path: src})
		if err != nil {
			return err
		}
		if !st.Exists {
			return fmt.Errorf("%s: no such file or directory", src)
		}
		local := dst
		if intoDir {
			// The name comes from the server: it must be one safe component.
			if strings.Contains(st.Name, "/") {
				return fmt.Errorf("unsafe name %q from server", st.Name)
			}
			if local, err = SafeJoin(dst, st.Name); err != nil {
				return err
			}
		} else if strings.HasSuffix(dst, "/") || strings.HasSuffix(dst, string(filepath.Separator)) {
			if !st.Dir {
				return fmt.Errorf("%s: no such directory", dst)
			}
		}
		if st.Dir {
			err = j.pullDir(cl, src, local, st.Mode)
		} else {
			err = j.pullFile(cl, Target{Path: src}, local)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (j *Job) pullFile(cl *Client, t Target, local string) error {
	key := "pull\x00" + t.String() + "\x00" + local
	if j.seen(key) {
		return nil
	}
	if fi, err := os.Lstat(local); err == nil && fi.IsDir() {
		return fmt.Errorf("%s is a directory", local)
	}
	got, err := cl.Download(t, local, j.progress(local))
	if err != nil {
		return err
	}
	j.Resumed += got
	j.Files++
	j.mark(key)
	return nil
}

func mkdirLocal(p string) error {
	fi, err := os.Lstat(p)
	switch {
	case err == nil && fi.IsDir():
		return nil
	case err == nil:
		return fmt.Errorf("%s exists and is not a directory", p)
	case !isNotExist(err):
		return err
	}
	return os.Mkdir(p, 0o700)
}

func (j *Job) pullDir(cl *Client, src, local string, mode uint32) error {
	entries, err := cl.List(Target{Path: src})
	if err != nil {
		return err
	}
	if err := mkdirLocal(local); err != nil {
		return err
	}
	type dirMode struct {
		p    string
		mode uint32
	}
	dirs := []dirMode{{local, mode}}
	for _, e := range entries {
		// Everything about e comes from the server: never trust the path.
		p, err := SafeJoin(local, e.Path)
		if err != nil {
			return err
		}
		switch {
		case e.Symlink:
			j.warn("skipping symlink %s:%s", src, e.Path)
		case e.Dir:
			if err := mkdirLocal(p); err != nil {
				return err
			}
			dirs = append(dirs, dirMode{p, e.Mode})
		default:
			if err := j.pullFile(cl, Target{Root: src, Path: e.Path}, p); err != nil {
				return err
			}
		}
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		if dirs[i].mode == 0 {
			continue
		}
		if err := os.Chmod(dirs[i].p, fs.FileMode(dirs[i].mode)&fs.ModePerm); err != nil {
			return err
		}
	}
	return nil
}
