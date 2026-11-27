package sso

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"aspis/internal/ca"
	"aspis/internal/svc"
)

func caSpec(name string) ca.Spec {
	return ca.Spec{KeyID: name, Principals: []string{name}, TTL: time.Hour}
}

func svcReq(kind, params string) svc.EnrollRequest {
	return svc.EnrollRequest{Kind: kind, Params: json.RawMessage(params), IP: "1.2.3.4"}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func mustReadFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func (e *env) pubMarshal(t *testing.T) string {
	t.Helper()
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(e.pub))
	if err != nil {
		t.Fatal(err)
	}
	return string(pub.Marshal())
}

// setExpiry edits members.json directly: the members package has no call for it.
func setExpiry(t *testing.T, e *env, name string, at time.Time) {
	t.Helper()
	var st map[string]any
	if err := json.Unmarshal([]byte(mustReadFile(t, e.ms.Path)), &st); err != nil {
		t.Fatal(err)
	}
	for _, m := range st["members"].([]any) {
		if mm := m.(map[string]any); mm["name"] == name {
			mm["expires_at"] = at.UTC().Format(time.RFC3339)
		}
	}
	b, _ := json.Marshal(st)
	if err := os.WriteFile(e.ms.Path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}
