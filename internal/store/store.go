// Package store persists small JSON state files atomically with mode 0600.
//
// All server state lives in the single aspd daemon process (rpc requests are
// proxied to it over a unix socket), so an in-process lock per path is enough.
package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

var (
	locksMu sync.Mutex
	locks   = map[string]*sync.Mutex{}
)

func lockFor(path string) *sync.Mutex {
	locksMu.Lock()
	defer locksMu.Unlock()
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	m, ok := locks[abs]
	if !ok {
		m = &sync.Mutex{}
		locks[abs] = m
	}
	return m
}

// Load decodes the JSON file at path into v. A missing file is not an error
// and leaves v untouched.
func Load(path string, v any) error {
	m := lockFor(path)
	m.Lock()
	defer m.Unlock()
	return load(path, v)
}

func load(path string, v any) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, v)
}

// Save atomically writes v as indented JSON to path with mode 0600,
// creating parent directories with mode 0700.
func Save(path string, v any) error {
	m := lockFor(path)
	m.Lock()
	defer m.Unlock()
	return save(path, v)
}

func save(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil && !isWindows() {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Update loads path into a fresh T, calls fn, and saves the result if fn
// returns nil. The whole read-modify-write holds the path's lock.
func Update[T any](path string, fn func(*T) error) error {
	m := lockFor(path)
	m.Lock()
	defer m.Unlock()
	var v T
	if err := load(path, &v); err != nil {
		return err
	}
	if err := fn(&v); err != nil {
		return err
	}
	return save(path, &v)
}
