package ca

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func userKey(t *testing.T) ssh.PublicKey {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestScopedShortLivedCert(t *testing.T) {
	c, err := LoadOrCreate(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	c.Now = func() time.Time { return now }
	cert, err := c.Sign(userKey(t), Spec{KeyID: "share:abc", Principals: []string{"aspguest"}, TTL: 30 * time.Minute,
		ForceCommand: "aspd guest abc", PTY: true})
	if err != nil {
		t.Fatal(err)
	}
	if cert.Permissions.CriticalOptions["force-command"] != "aspd guest abc" {
		t.Fatal("force-command missing")
	}
	for _, ext := range []string{"permit-port-forwarding", "permit-agent-forwarding", "permit-X11-forwarding", "permit-user-rc"} {
		if _, ok := cert.Permissions.Extensions[ext]; ok {
			t.Fatalf("%s must not be granted", ext)
		}
	}
	if err := c.Check(cert, "aspguest", now.Add(10*time.Minute)); err != nil {
		t.Fatalf("valid cert rejected: %v", err)
	}
	if err := c.Check(cert, "aspguest", now.Add(31*time.Minute)); err == nil {
		t.Fatal("expired cert accepted")
	}
	if err := c.Check(cert, "root", now); err == nil {
		t.Fatal("wrong principal accepted")
	}
	other, _ := LoadOrCreate(t.TempDir())
	if err := other.Check(cert, "aspguest", now); err == nil {
		t.Fatal("foreign CA accepted")
	}
}

func TestSignRejectsUnscoped(t *testing.T) {
	c, _ := LoadOrCreate(t.TempDir())
	if _, err := c.Sign(userKey(t), Spec{TTL: time.Hour}); err == nil {
		t.Fatal("no principals accepted")
	}
	if _, err := c.Sign(userKey(t), Spec{Principals: []string{"a"}}); err == nil {
		t.Fatal("no TTL accepted")
	}
	if _, err := c.Sign(userKey(t), Spec{Principals: []string{"a"}, TTL: 30 * 24 * time.Hour}); err == nil {
		t.Fatal("long TTL accepted")
	}
}

func TestReloadKeepsKey(t *testing.T) {
	dir := t.TempDir()
	a, _ := LoadOrCreate(dir)
	b, err := LoadOrCreate(dir)
	if err != nil || string(a.AuthorizedKey()) != string(b.AuthorizedKey()) {
		t.Fatal("CA key changed on reload")
	}
}
