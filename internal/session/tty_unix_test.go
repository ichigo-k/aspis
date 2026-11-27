//go:build !windows

package session

import (
	"os"
	"testing"
)

func TestRealShellOverUnixSocket(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh")
	}
	t.Setenv("SHELL", "/bin/sh")
	dir, err := os.MkdirTemp("/tmp", "aspt") // short path: unix socket paths are limited to ~104 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	realShellRoundTrip(t, dir, "echo asp-$((6*7*1001))", "asp-42042", "\n")
}
