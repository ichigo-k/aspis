package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/crypto/ssh"

	"aspis/internal/enroll"
	"aspis/internal/sshconfig"
)

// asp join <host> <session> --code <code> [--as <name>] [--enroll-port N] [-p N]
//
// The code looks like CODE.PIN. CODE goes to the server's enrollment endpoint
// with a fresh public key; PIN is the server certificate's fingerprint, which
// the connection must match. The server answers with a short-lived SSH
// certificate that opens that one session, then asp runs ssh with it. The key
// and certificate live in a private folder that is removed afterwards.
func init() {
	Register(&Command{Name: "join", Usage: "<host> <session> --code <code> [--as <name>] [--enroll-port N] [-p <ssh port>]",
		Summary: "join a shared session", Group: "2 Shared sessions", Run: runJoin})
}

var guestNameRe = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

type joinGrant struct {
	Cert     string `json:"cert"`
	User     string `json:"user"`
	Session  string `json:"session"`
	Guest    string `json:"guest"`
	ReadOnly bool   `json:"read_only"`
	HostKey  string `json:"host_key"`
}

func runJoin(env *Env, args []string) error {
	var pos []string
	var code, as string
	enrollPort, sshPort := enroll.DefaultPort, 22
	for i := 0; i < len(args); i++ {
		a := args[i]
		next := func() (string, bool) {
			if i+1 >= len(args) {
				return "", false
			}
			i++
			return args[i], true
		}
		switch a {
		case "--code":
			v, ok := next()
			if !ok {
				return ErrUsage
			}
			code = v
		case "--as":
			v, ok := next()
			if !ok {
				return ErrUsage
			}
			as = v
		case "--enroll-port", "-p":
			v, ok := next()
			if !ok {
				return ErrUsage
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 65535 {
				return fmt.Errorf("bad port %q", v)
			}
			if a == "-p" {
				sshPort = n
			} else {
				enrollPort = n
			}
		default:
			if strings.HasPrefix(a, "-") {
				return ErrUsage
			}
			pos = append(pos, a)
		}
	}
	if len(pos) != 2 || code == "" {
		return ErrUsage
	}
	host, sess := pos[0], pos[1]
	if _, h, err := sshconfig.ParseTarget(host); err != nil || h != host {
		return fmt.Errorf("bad host %q", host)
	}
	if err := sshconfig.ValidName(sess); err != nil {
		return fmt.Errorf("bad session name %q", sess)
	}
	secret, pin, ok := strings.Cut(code, ".")
	if !ok || secret == "" || pin == "" {
		return fmt.Errorf("that code is incomplete: use the whole thing the owner sent, CODE.FINGERPRINT")
	}
	if as == "" {
		as = defaultGuestName()
	}
	as = guestNameRe.ReplaceAllString(as, "-")
	if len(as) > 32 {
		as = as[:32]
	}

	dir, err := os.MkdirTemp("", "asp-join-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.Chmod(dir, 0o700); err != nil && runtime.GOOS != "windows" {
		return err
	}
	keyPath := filepath.Join(dir, "id")
	pubLine, err := writeGuestKey(keyPath)
	if err != nil {
		return err
	}

	var g joinGrant
	err = enroll.Post(env.Context(), fmt.Sprintf("%s:%d", host, enrollPort), pin, "share",
		map[string]string{"code": secret, "guest": as, "pubkey": pubLine}, &g)
	if err != nil {
		return fmt.Errorf("could not join: %w", err)
	}
	if g.Cert == "" || g.User == "" {
		return fmt.Errorf("the server sent an incomplete answer")
	}
	// The user name goes in front of the host on the ssh command line, so a
	// value like "-oProxyCommand=..." must never get through.
	if u, _, err := sshconfig.ParseTarget(g.User + "@" + host); err != nil || u != g.User || strings.HasPrefix(g.User, "-") {
		return fmt.Errorf("the server sent a user name asp will not use")
	}
	certPath := keyPath + "-cert.pub"
	if err := os.WriteFile(certPath, []byte(g.Cert+"\n"), 0o600); err != nil {
		return err
	}

	sshArgs := []string{
		"-t", "-p", strconv.Itoa(sshPort),
		"-i", keyPath, "-o", "CertificateFile=" + certPath,
		"-o", "IdentitiesOnly=yes", "-o", "IdentityAgent=none",
		"-o", "PasswordAuthentication=no", "-o", "KbdInteractiveAuthentication=no",
	}
	if g.HostKey != "" {
		kh := filepath.Join(dir, "known_hosts")
		name := host
		if sshPort != 22 {
			name = fmt.Sprintf("[%s]:%d", host, sshPort)
		}
		if err := os.WriteFile(kh, []byte(name+" "+g.HostKey+"\n"), 0o600); err != nil {
			return err
		}
		sshArgs = append(sshArgs, "-o", "UserKnownHostsFile="+kh, "-o", "StrictHostKeyChecking=yes")
	} else {
		fmt.Fprintln(env.Stderr, "note: the server did not send its SSH host key, so ssh will ask you to confirm it.")
	}
	sshArgs = append(sshArgs, sshKeepAlive...)
	sshArgs = append(sshArgs, g.User+"@"+host)

	mode := "you can type"
	if g.ReadOnly {
		mode = "read-only"
	}
	fmt.Fprintf(env.Stderr, "joining %s as %s (%s). Ctrl-b then d leaves.\n", g.Session, g.Guest, mode)
	return env.Exec("ssh", sshArgs)
}

func defaultGuestName() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		n := u.Username
		if i := strings.LastIndexAny(n, `\`); i >= 0 {
			n = n[i+1:]
		}
		return n
	}
	return "guest"
}

// writeGuestKey makes a new ed25519 key at path (mode 0600) and returns its
// public half in authorized_keys form.
func writeGuestKey(path string) (string, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	block, err := ssh.MarshalPrivateKey(priv, "asp guest")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		return "", err
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))), nil
}
