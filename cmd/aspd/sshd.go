package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"aspis/internal/ca"
	"aspis/internal/daemon"
	"aspis/internal/members"
	"aspis/internal/svc"
)

// `aspd setup-sshd [--apply]` makes sshd trust aspd's certificate authority,
// which shared-session certificates need. Without --apply it only prints what
// it would do. With --apply (as root) it writes one drop-in file, checks the
// result with `sshd -t`, and removes the file again if the check fails. It
// never edits sshd_config itself and never reloads sshd.
func init() {
	svc.RegisterSubcommand(svc.Subcommand{
		Name:    "setup-sshd",
		Summary: "make sshd trust aspd's certificates: setup-sshd [--apply]",
		Run:     runSetupSSHD,
	})
}

const sshdDropIn = "/etc/ssh/sshd_config.d/50-aspd.conf"

var includeRe = regexp.MustCompile(`(?mi)^\s*Include\s+.*sshd_config\.d/`)

// dropInText is the sshd drop-in. AuthorizedPrincipalsCommand asks aspd at
// every certificate login whether the account is still allowed, which is what
// makes revoke, expiry and kick work before a certificate runs out. The
// command runs as root: aspd must read its own state, and sshd insists the
// program and its folders are root-owned. It takes only the user name sshd
// gives it. AuthorizedKeysFile adds the root-owned key folder aspd writes to.
//
// sshd runs the command with an empty environment, so the state folder is
// passed as an argument (not ASPD_STATE). Paths are double-quoted.
func dropInText(caPub, aspdPath, stateDir string) (string, error) {
	q := map[string]string{}
	for k, p := range map[string]string{"ca": caPub, "aspd": aspdPath, "state": stateDir} {
		if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\"\\\x00\r\n") {
			return "", fmt.Errorf("cannot put %q into the sshd config safely", p)
		}
		q[k] = `"` + p + `"`
	}
	// sshd checks that AuthorizedPrincipalsCommand starts with "/" before it
	// reads quotes, so a quoted program path is refused ("must be an absolute
	// path"). The program is written bare, which means it cannot hold spaces.
	if strings.ContainsAny(aspdPath, " \t") {
		return "", fmt.Errorf("aspd path %q has a space; sshd cannot run it. Install aspd to /usr/local/bin/aspd", aspdPath)
	}
	q["aspd"] = aspdPath
	return "# Managed by aspd (aspd setup-sshd). Lets sshd accept certificates signed by aspd.\n" +
		"TrustedUserCAKeys " + q["ca"] + "\n" +
		"AuthorizedPrincipalsCommand " + q["aspd"] + " principals --state " + q["state"] + " %u\n" +
		"AuthorizedPrincipalsCommandUser root\n" +
		"AuthorizedKeysFile .ssh/authorized_keys " + members.KeysDir + "/%u\n", nil
}

func init() {
	svc.RegisterSubcommand(svc.Subcommand{
		Name:    "principals",
		Summary: "(internal) sshd AuthorizedPrincipalsCommand: principals <user>",
		Run:     runPrincipals,
	})
}

// runPrincipals prints the user name when that account may log in with a
// certificate, and prints nothing (so sshd refuses) when it may not.
func runPrincipals(_ context.Context, args []string) error {
	usage := errors.New("usage: aspd principals --state <dir> <user>")
	stateDir := ""
	if len(args) == 3 && args[0] == "--state" {
		stateDir, args = args[1], args[2:]
		if !filepath.IsAbs(stateDir) && !strings.HasPrefix(stateDir, "/") {
			return usage
		}
	}
	if len(args) != 1 || args[0] == "" || strings.ContainsAny(args[0], " \t\r\n\x00") {
		return usage
	}
	if stateDir == "" { // by hand only; the sshd drop-in always passes --state
		cfg, err := daemon.LoadConfig()
		if err != nil {
			return err
		}
		stateDir = cfg.StateDir
	}
	if members.CanLogin(stateDir, args[0], time.Now()) {
		fmt.Println(args[0])
	}
	return nil
}

func runSetupSSHD(_ context.Context, args []string) error {
	apply := false
	for _, a := range args {
		if a != "--apply" {
			return errors.New("usage: aspd setup-sshd [--apply]")
		}
		apply = true
	}
	if runtime.GOOS == "windows" {
		return errors.New("setup-sshd is for Linux and Mac servers; on Windows add TrustedUserCAKeys to sshd_config by hand")
	}
	cfg, err := daemon.LoadConfig()
	if err != nil {
		return err
	}
	caDir := filepath.Join(cfg.StateDir, "ca")
	if _, err := ca.LoadOrCreate(caDir); err != nil {
		return err
	}
	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}
	if err != nil {
		return err
	}
	text, err := dropInText(filepath.Join(caDir, "user_ca.pub"), self, cfg.StateDir)
	if err != nil {
		return err
	}

	if !apply {
		fmt.Printf("Would write %s:\n\n%s\n", sshdDropIn, text)
		fmt.Println("Then run: sshd -t && systemctl reload sshd")
		fmt.Println("Apply it with: sudo aspd setup-sshd --apply")
		return nil
	}
	if os.Geteuid() != 0 {
		return errors.New("--apply needs root (try: sudo aspd setup-sshd --apply)")
	}
	main, err := os.ReadFile("/etc/ssh/sshd_config")
	if err != nil {
		return err
	}
	if !includeRe.Match(main) {
		return fmt.Errorf("/etc/ssh/sshd_config does not include sshd_config.d; add this line to it yourself:\n%s", text)
	}
	if old, err := os.ReadFile(sshdDropIn); err == nil && string(old) == text {
		fmt.Println("already set up:", sshdDropIn)
		return nil
	}
	if err := os.WriteFile(sshdDropIn, []byte(text), 0o644); err != nil {
		return err
	}
	if out, err := exec.Command("sshd", "-t").CombinedOutput(); err != nil {
		_ = os.Remove(sshdDropIn)
		return fmt.Errorf("sshd rejected the change, so it was removed: %v\n%s", err, out)
	}
	fmt.Println("wrote", sshdDropIn)
	fmt.Println("Now reload sshd:  systemctl reload sshd   (keep your current login open until you have tested)")
	return nil
}
