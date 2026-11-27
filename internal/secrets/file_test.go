package secrets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileStoreSealsValues(t *testing.T) {
	dir := t.TempDir()
	f := &FileStore{Path: filepath.Join(dir, "s.json"), KeyPath: filepath.Join(dir, "s.key")}
	if err := f.Set("sso.github.client_secret", "hunter2-very-secret"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(f.Path)
	if strings.Contains(string(b), "hunter2") {
		t.Fatal("value stored in plain text")
	}
	v, err := f.Get("sso.github.client_secret")
	if err != nil || v != "hunter2-very-secret" {
		t.Fatalf("%q %v", v, err)
	}
	l, _ := f.List()
	if len(l) != 1 || strings.Contains(l[0].Masked, "hunter2") {
		t.Fatalf("list: %+v", l)
	}
	if _, err := f.Get("nope"); err != ErrNotFound {
		t.Fatalf("missing: %v", err)
	}
	if err := f.Delete("sso.github.client_secret"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Get("sso.github.client_secret"); err != ErrNotFound {
		t.Fatalf("after delete: %v", err)
	}
}

func TestFileStoreValueBoundToName(t *testing.T) {
	dir := t.TempDir()
	f := &FileStore{Path: filepath.Join(dir, "s.json"), KeyPath: filepath.Join(dir, "s.key")}
	_ = f.Set("a", "one-secret-value")
	_ = f.Set("b", "two-secret-value")
	// Swap the sealed values in the file: opening must fail, not leak the other value.
	b, _ := os.ReadFile(f.Path)
	var st fileState
	_ = json.Unmarshal(b, &st)
	st.Secrets["a"], st.Secrets["b"] = st.Secrets["b"], st.Secrets["a"]
	nb, _ := json.Marshal(st)
	_ = os.WriteFile(f.Path, nb, 0o600)
	if v, err := f.Get("a"); err == nil {
		t.Fatalf("swapped value opened: %q", v)
	}
}
