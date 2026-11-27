//go:build windows

package session

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// A real cmd.exe on a real ConPTY behind a real unix socket.
func TestRealShellOnConPTY(t *testing.T) {
	t.Setenv("ASPD_SHELL", "cmd.exe")
	realShellRoundTrip(t, shortTemp(t), "set /a 6*7*1001", "42042", "\r")
}

func TestWindowsDirIsPrivateAndChecked(t *testing.T) {
	me, err := Self()
	if err != nil {
		t.Fatal(err)
	}
	dir := shortTemp(t) + `\s`
	if err := ensureDir(dir, me); err != nil {
		t.Fatal(err)
	}
	if err := checkDir(dir, me); err != nil {
		t.Fatal(err)
	}
	ln, err := listenIn(dir, "w")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := checkSocket(socketPath(dir, "w"), me); err != nil {
		t.Fatal(err)
	}

	// Another ordinary user must not be accepted as the owner. When this
	// account's files are owned by the Administrators group, that owner is
	// trusted for everyone, so the check cannot be shown here.
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	owner, _, _ := sd.Owner()
	if s := owner.String(); s == sidAdministrators || s == sidSystem {
		t.Skipf("directory is owned by %s; cannot test the wrong-owner case", s)
	}
	other := *me
	other.Uid = "S-1-5-21-1-2-3-1234"
	if checkDir(dir, &other) == nil {
		t.Fatal("directory accepted for a user who does not own it")
	}
	if checkSocket(socketPath(dir, "w"), &other) == nil {
		t.Fatal("socket accepted for a user who does not own it")
	}
}

func TestStaleSocketIsDetected(t *testing.T) {
	dir := t.TempDir()
	if _, err := dialIn(dir, "gone"); !IsNoSession(err) {
		t.Fatalf("missing socket: %v", err)
	}
}

// shortTemp returns a short directory: unix-socket paths on Windows are limited
// to 108 bytes, and the default test temp path is longer.
func shortTemp(t *testing.T) string {
	t.Helper()
	base := os.Getenv("SystemDrive")
	if base == "" {
		base = "C:"
	}
	d, err := os.MkdirTemp(base+`\`, "asp")
	if err != nil {
		d, err = os.MkdirTemp("", "a")
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return filepath.Clean(d)
}
