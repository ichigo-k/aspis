//go:build !windows

package members

import (
	"errors"
	"os"
	"syscall"
)

// checkOwnedByUs refuses a key directory that someone else owns or that group
// or others can write to. aspd runs as root, so this means root-owned.
func checkOwnedByUs(fi os.FileInfo) error {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || int(st.Uid) != os.Geteuid() {
		return errors.New("not owned by the account running aspd")
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return errors.New("writable by group or others")
	}
	return nil
}
