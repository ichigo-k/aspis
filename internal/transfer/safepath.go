package transfer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// SafeJoin joins a slash-separated relative path received from the other side
// onto root, for recursive receives. It rejects anything that could land
// outside root: absolute paths, "..", empty or "." components, and (on
// Windows) backslashes, colons and drive letters. It also refuses to go
// through an existing symlink below root, so a symlink inside the destination
// can never redirect a write elsewhere. root itself is trusted (the user chose it).
func SafeJoin(root, rel string) (string, error) {
	if err := checkRel(rel); err != nil {
		return "", err
	}
	cur := root
	for _, part := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			break // nothing below exists yet, so there are no links to follow
		}
		if err != nil {
			return "", err
		}
		if fi.Mode()&fs.ModeSymlink != 0 {
			return "", fmt.Errorf("refusing to write through symlink %s", cur)
		}
	}
	return filepath.Join(root, filepath.FromSlash(rel)), nil
}

func checkRel(rel string) error {
	bad := func(why string) error { return fmt.Errorf("unsafe path %q: %s", rel, why) }
	switch {
	case rel == "":
		return bad("empty")
	case strings.ContainsRune(rel, 0):
		return bad("NUL byte")
	case strings.HasPrefix(rel, "/"):
		return bad("absolute")
	}
	if runtime.GOOS == "windows" && strings.ContainsAny(rel, `\:`) {
		return bad("backslash or colon")
	}
	for _, part := range strings.Split(rel, "/") {
		switch part {
		case "":
			return bad("empty component")
		case ".", "..":
			return bad("dot component")
		}
	}
	return nil
}
