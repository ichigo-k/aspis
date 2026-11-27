package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

var keyFileRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// runKeys lists the public keys in the ssh directory, or creates a new key.
// Key generation and fingerprints are done by ssh-keygen: asp never handles
// private key material itself.
func runKeys(env *Env, args []string) error {
	if len(args) > 0 && args[0] == "new" {
		return runKeysNew(env, args[1:])
	}
	if len(args) != 0 {
		return ErrUsage
	}
	pubs, err := filepath.Glob(filepath.Join(env.SSHDir, "*.pub"))
	if err != nil {
		return err
	}
	if len(pubs) == 0 {
		fmt.Fprintln(env.Stdout, "no keys yet. Create one with: asp keys new [--passkey]")
		return nil
	}
	run := execOf(env)
	for _, p := range pubs {
		if err := run("ssh-keygen", []string{"-l", "-f", p}); err != nil {
			return err
		}
	}
	return nil
}

func runKeysNew(env *Env, args []string) error {
	fs := newFlags("keys new")
	passkey := fs.Bool("passkey", false, "make a FIDO2 hardware key")
	name := fs.String("name", "", "file name inside the ssh directory")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 0 {
		return ErrUsage
	}

	keyType, def := "ed25519", "id_ed25519"
	if *passkey {
		keyType, def = "ed25519-sk", "id_ed25519_sk"
	}
	file := *name
	if file == "" {
		file = def
	}
	if !keyFileRe.MatchString(file) {
		return fmt.Errorf("bad key file name %q (use letters, digits, . _ -)", file)
	}
	path := filepath.Join(env.SSHDir, file)
	for _, p := range []string{path, path + ".pub"} {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("%s already exists; pick another with --name", p)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.MkdirAll(env.SSHDir, 0o700); err != nil {
		return err
	}
	if *passkey {
		fmt.Fprintln(env.Stdout, "Insert your security key. Touch it when it blinks.")
	}
	// ssh-keygen asks for the passphrase itself, on the terminal.
	return execOf(env)("ssh-keygen", []string{"-t", keyType, "-f", path})
}
