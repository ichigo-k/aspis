// Package ca is aspd's SSH user certificate authority, built only on
// golang.org/x/crypto/ssh (no custom crypto).
//
// sshd trusts it through `TrustedUserCAKeys <state>/ca/user_ca.pub`. Certs are
// always short-lived and carry exactly the permissions a Spec grants: the
// zero Spec grants nothing beyond login (no pty, no forwarding, no agent).
package ca

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"golang.org/x/crypto/ssh"
)

// CA signs user certificates.
type CA struct {
	signer ssh.Signer
	Now    func() time.Time
}

// Spec describes one certificate.
type Spec struct {
	KeyID        string        // shown in sshd logs, e.g. "share:<id>:guest" or "sso:github:alice"
	Principals   []string      // unix users the cert may log in as; required
	TTL          time.Duration // required, > 0
	ForceCommand string        // if set, sshd runs only this command
	SourceAddr   string        // optional comma-separated CIDRs
	PTY          bool          // permit-pty
	PortForward  bool          // permit-port-forwarding
	AgentForward bool          // permit-agent-forwarding
	UserRC       bool          // permit-user-rc
	X11          bool          // permit-X11-forwarding
}

// LoadOrCreate loads the CA key from dir/user_ca (creating an ed25519 key
// with mode 0600 if missing) and writes dir/user_ca.pub.
func LoadOrCreate(dir string) (*CA, error) {
	keyPath := filepath.Join(dir, "user_ca")
	b, err := os.ReadFile(keyPath)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		block, err := ssh.MarshalPrivateKey(priv, "aspd user CA")
		if err != nil {
			return nil, err
		}
		b = pem.EncodeToMemory(block)
		// O_EXCL: never write through a file or link that appeared meanwhile.
		f, err := os.OpenFile(keyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(b); err != nil {
			f.Close()
			return nil, err
		}
		if err := f.Close(); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	} else if fi, err := os.Lstat(keyPath); err != nil {
		return nil, err
	} else if !fi.Mode().IsRegular() || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0) {
		return nil, fmt.Errorf("ca: %s must be a plain file readable only by its owner (chmod 600)", keyPath)
	}
	signer, err := ssh.ParsePrivateKey(b)
	if err != nil {
		return nil, fmt.Errorf("parse CA key: %w", err)
	}
	c := &CA{signer: signer, Now: time.Now}
	if err := os.WriteFile(filepath.Join(dir, "user_ca.pub"), c.AuthorizedKey(), 0o644); err != nil {
		return nil, err
	}
	return c, nil
}

// New wraps an existing signer (tests).
func New(s ssh.Signer) *CA { return &CA{signer: s, Now: time.Now} }

// PublicKey is the CA public key.
func (c *CA) PublicKey() ssh.PublicKey { return c.signer.PublicKey() }

// AuthorizedKey is the CA public key in authorized_keys format (with newline).
func (c *CA) AuthorizedKey() []byte { return ssh.MarshalAuthorizedKey(c.signer.PublicKey()) }

// Sign issues a certificate for pub according to spec.
func (c *CA) Sign(pub ssh.PublicKey, spec Spec) (*ssh.Certificate, error) {
	if len(spec.Principals) == 0 {
		return nil, errors.New("ca: at least one principal is required")
	}
	if spec.TTL <= 0 {
		return nil, errors.New("ca: TTL is required")
	}
	if spec.TTL > 7*24*time.Hour {
		return nil, errors.New("ca: TTL longer than 7 days is not allowed")
	}
	now := c.Now()
	var serial [8]byte
	if _, err := rand.Read(serial[:]); err != nil {
		return nil, err
	}
	perms := ssh.Permissions{CriticalOptions: map[string]string{}, Extensions: map[string]string{}}
	if spec.ForceCommand != "" {
		perms.CriticalOptions["force-command"] = spec.ForceCommand
	}
	if spec.SourceAddr != "" {
		perms.CriticalOptions["source-address"] = spec.SourceAddr
	}
	for ext, on := range map[string]bool{
		"permit-pty": spec.PTY, "permit-port-forwarding": spec.PortForward,
		"permit-agent-forwarding": spec.AgentForward, "permit-user-rc": spec.UserRC,
		"permit-X11-forwarding": spec.X11,
	} {
		if on {
			perms.Extensions[ext] = ""
		}
	}
	cert := &ssh.Certificate{
		Key:             pub,
		Serial:          binary.BigEndian.Uint64(serial[:]),
		CertType:        ssh.UserCert,
		KeyId:           spec.KeyID,
		ValidPrincipals: append([]string(nil), spec.Principals...),
		ValidAfter:      uint64(now.Add(-time.Minute).Unix()), // small clock-skew allowance
		ValidBefore:     uint64(now.Add(spec.TTL).Unix()),
		Permissions:     perms,
	}
	if err := cert.SignCert(rand.Reader, c.signer); err != nil {
		return nil, err
	}
	return cert, nil
}

// Check verifies that cert was signed by this CA, is a user cert valid for
// principal at time now. It mirrors what sshd enforces (for tests and for
// aspd's own checks).
func (c *CA) Check(cert *ssh.Certificate, principal string, now time.Time) error {
	checker := ssh.CertChecker{
		IsUserAuthority: func(auth ssh.PublicKey) bool {
			return string(auth.Marshal()) == string(c.signer.PublicKey().Marshal())
		},
		Clock:                    func() time.Time { return now },
		SupportedCriticalOptions: []string{"force-command", "source-address"},
	}
	if !checker.IsUserAuthority(cert.SignatureKey) {
		return errors.New("ca: certificate not signed by this CA")
	}
	return checker.CheckCert(principal, cert)
}
