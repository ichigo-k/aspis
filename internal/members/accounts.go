package members

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/rpc"
	"aspis/internal/store"
)

// RunFunc runs one command with an argument list (never a shell string).
type RunFunc func(ctx context.Context, name string, args ...string) error

type createdState struct {
	Names []string `json:"names"`
	// UIDs remembers the uid each account got. If a name was deleted by hand
	// and later reused by some other account, the uid differs and aspd treats
	// that account as not its own.
	UIDs map[string]int `json:"uids,omitempty"`
}

// unixAccounts manages real unix accounts with useradd and friends.
// The zero value works on a server; every field exists so tests can fake it.
//
// Safety rule: it only touches accounts it created itself. The names it made
// are saved in Path. root and system users are never touched.
type unixAccounts struct {
	Path    string // JSON list of account names aspd created
	KeysDir string // root-owned directory with one key file per member

	OS         string                                                   // "" = runtime.GOOS
	Run        RunFunc                                                  // "" = real exec
	Lookup     func(name string) (home string, uid, gid int, err error) // "" = os/user
	GroupExist func(name string) bool
}

func (u unixAccounts) goos() string {
	if u.OS != "" {
		return u.OS
	}
	return runtime.GOOS
}

func (u unixAccounts) supported() error {
	if g := u.goos(); g != "linux" && g != "darwin" {
		return rpc.Errorf(rpc.CodeInternal, "members need a Linux/Mac server")
	}
	return nil
}

func (u unixAccounts) run(ctx context.Context, name string, args ...string) error {
	if u.Run != nil {
		return u.Run(ctx, name, args...)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(out.String()))
	}
	return nil
}

func (u unixAccounts) lookup(name string) (string, int, int, error) {
	if u.Lookup != nil {
		return u.Lookup(name)
	}
	x, err := user.Lookup(name)
	if err != nil {
		return "", 0, 0, err
	}
	uid, err1 := strconv.Atoi(x.Uid)
	gid, err2 := strconv.Atoi(x.Gid)
	if err1 != nil || err2 != nil {
		return "", 0, 0, fmt.Errorf("bad ids for %s", name)
	}
	return x.HomeDir, uid, gid, nil
}

func (u unixAccounts) groupExists(name string) bool {
	if u.GroupExist != nil {
		return u.GroupExist(name)
	}
	_, err := user.LookupGroup(name)
	return err == nil
}

// Exists implements Accounts.
func (u unixAccounts) Exists(name string) bool {
	_, _, _, err := u.lookup(name)
	return err == nil
}

func (u unixAccounts) created(name string) bool {
	var st createdState
	if u.Path == "" || store.Load(u.Path, &st) != nil {
		return false
	}
	for _, n := range st.Names {
		if n != name {
			continue
		}
		if want, ok := st.UIDs[name]; ok {
			_, uid, _, err := u.lookup(name)
			return err == nil && uid == want
		}
		return true
	}
	return false
}

// forget drops a name from the created list (the account no longer exists).
func (u unixAccounts) forget(name string) {
	if u.Path == "" {
		return
	}
	_ = store.Update(u.Path, func(st *createdState) error {
		st.Names = withoutStr(st.Names, name)
		delete(st.UIDs, name)
		return nil
	})
}

func (u unixAccounts) guard(name string) error {
	if !nameRe.MatchString(name) || reserved[name] {
		return rpc.Errorf(rpc.CodeInvalid, "bad account name %q", name)
	}
	return nil
}

// Ensure implements Accounts.
func (u unixAccounts) Ensure(name string, keys []string, admin bool) error {
	if err := u.supported(); err != nil {
		return err
	}
	if err := u.guard(name); err != nil {
		return err
	}
	// No keys is allowed: sign-in (SSO) members log in with short-lived
	// certificates and have an empty authorized_keys file.
	for _, k := range keys {
		if !bareKey(k) {
			return rpc.Errorf(rpc.CodeInvalid, "bad key")
		}
	}
	ctx := context.Background()
	if u.Exists(name) {
		if !u.created(name) {
			return rpc.Errorf(rpc.CodeForbidden, "account %q exists and was not created by aspd; refusing to touch it", name)
		}
	} else {
		if u.Path == "" {
			return rpc.Errorf(rpc.CodeInternal, "no state path for created accounts")
		}
		if err := u.run(ctx, "useradd", "-m", "-s", "/bin/bash", "--", name); err != nil {
			return err
		}
		_, uid, _, lerr := u.lookup(name)
		err := store.Update(u.Path, func(st *createdState) error {
			st.Names = append(withoutStr(st.Names, name), name)
			if lerr == nil {
				if st.UIDs == nil {
					st.UIDs = map[string]int{}
				}
				st.UIDs[name] = uid
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	if err := u.writeKeys(name, keys); err != nil {
		return err
	}
	return u.setAdmin(ctx, name, admin)
}

// bareKey reports whether k is one plain public key line: it parses, has no
// options and no line breaks. Ensure refuses anything else (defence in depth).
func bareKey(k string) bool {
	if strings.ContainsAny(k, "\r\n") {
		return false
	}
	pub, _, opts, _, err := ssh.ParseAuthorizedKey([]byte(k))
	return err == nil && len(opts) == 0 && pub != nil
}

// NameTaken reports whether a unix user or group already uses the name, so a
// new member can never be given the name of a service account or group.
func (u unixAccounts) NameTaken(name string) bool {
	return u.Exists(name) || u.groupExists(name)
}

// setAdmin adds or removes the admin group. A failure is returned: a demotion
// that did not happen must not be reported as done. Removing a group the user
// is not in is fine (gpasswd says so, and that is not an error here).
func (u unixAccounts) setAdmin(ctx context.Context, name string, admin bool) error {
	group := "wheel"
	if u.groupExists("sudo") {
		group = "sudo"
	}
	if admin {
		if !u.groupExists(group) {
			return rpc.Errorf(rpc.CodeInternal, "this server has no sudo or wheel group")
		}
		return u.run(ctx, "usermod", "-aG", group, "--", name)
	}
	for _, g := range []string{"sudo", "wheel"} {
		if !u.groupExists(g) {
			continue
		}
		if err := u.run(ctx, "gpasswd", "-d", name, g); err != nil && !strings.Contains(err.Error(), "is not a member") {
			return err
		}
	}
	return nil
}

// KeysDir is where sshd reads member keys (see AuthorizedKeysFile in
// `aspd setup-sshd`). It must be owned by root and never writable by a member.
// aspd writes keys only here and never inside a member's home directory, so a
// member cannot trick root with a symlink in a path the member controls.
var KeysDir = "/etc/ssh/aspd-keys"

// writeKeys replaces the member's key file in KeysDir. The file is written to
// a temporary name in the same directory and renamed over the old one, so a
// symlink planted at the final name is replaced, never followed.
func (u unixAccounts) writeKeys(name string, keys []string) error {
	dir := u.KeysDir
	if dir == "" || !filepath.IsAbs(dir) || !nameRe.MatchString(name) {
		return fmt.Errorf("bad key directory or name")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	fi, err := os.Lstat(dir) // Lstat: a symlink here is refused, not followed
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return fmt.Errorf("%s is not a plain directory; refusing", dir)
	}
	if err := checkOwnedByUs(fi); err != nil {
		return fmt.Errorf("%s: %v; refusing", dir, err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ak-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o644); err != nil { // sshd reads it as the member
		tmp.Close()
		return err
	}
	body := ""
	if len(keys) > 0 {
		body = strings.Join(keys, "\n") + "\n"
	}
	if _, err := tmp.WriteString(body); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

// removeHomeKeys deletes ~/.ssh/authorized_keys so keys the member added
// themselves (or that predate the key folder) stop working too. It only unlinks
// and never writes through a path the member controls: the home folder and
// .ssh must each be a real directory (Lstat, not a symlink), and the last name
// is unlinked, not followed. Anything odd is left alone. That is safe because
// the account lock, expiry and the principals command already refuse the login;
// this is an extra layer, so it never fails a revoke.
// shortcut: Lstat-then-unlink is not atomic; the account is locked and its
// processes are killed first, so the member cannot swap paths in between.
func (u unixAccounts) removeHomeKeys(name string) {
	home, _, _, err := u.lookup(name)
	if err != nil || !filepath.IsAbs(home) {
		return
	}
	sshDir := filepath.Join(home, ".ssh")
	for _, d := range []string{home, sshDir} {
		fi, err := os.Lstat(d)
		if err != nil || !fi.IsDir() { // IsDir is false for a symlink
			return
		}
	}
	_ = os.Remove(filepath.Join(sshDir, "authorized_keys"))
}

// Disable implements Accounts.
func (u unixAccounts) Disable(name string) error {
	if err := u.supported(); err != nil {
		return err
	}
	if err := u.guard(name); err != nil {
		return err
	}
	if !u.Exists(name) {
		u.forget(name) // already gone; a later account with this name is not ours
		return nil
	}
	if !u.created(name) {
		return rpc.Errorf(rpc.CodeForbidden, "account %q was not created by aspd; refusing to touch it", name)
	}
	ctx := context.Background()
	if err := u.writeKeys(name, nil); err != nil {
		return err
	}
	// -L locks the password, -e 1 expires the account. sshd refuses an expired
	// account even when it would let a locked one in with a key or certificate.
	if err := u.run(ctx, "usermod", "-L", "-e", "1", "--", name); err != nil {
		return err
	}
	_ = u.run(ctx, "pkill", "-KILL", "-u", name)
	// Only now, with the account locked and its processes killed, remove the
	// key file in the member's own home (see removeHomeKeys).
	u.removeHomeKeys(name)
	// Drop sudo too, so nothing is left if the account is ever unlocked. A
	// failure here is not fatal: the account is already locked and expired.
	_ = u.setAdmin(ctx, name, false)
	return nil
}

var _ Accounts = unixAccounts{}
