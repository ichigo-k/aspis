package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"time"

	"aspis/internal/store"
)

// FileStore keeps secrets in one JSON file, each value sealed with AES-256-GCM.
// The key is a separate 0600 file next to it. Both live in aspd's 0700 state
// directory, so only root can read them. Encryption keeps values out of
// backups or copies of the data file that do not include the key.
type FileStore struct {
	Path    string // sealed values (JSON)
	KeyPath string // 32 random bytes
	Now     func() time.Time
}

type sealed struct {
	Value     string    `json:"value"` // base64(nonce | ciphertext)
	Masked    string    `json:"masked"`
	UpdatedAt time.Time `json:"updated_at"`
}

type fileState struct {
	Secrets map[string]sealed `json:"secrets"`
}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,99}$`)

const maxValue = 8 << 10

func (f *FileStore) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

// key loads the key, creating it on first use with O_EXCL and mode 0600.
func (f *FileStore) key() ([]byte, error) {
	b, err := os.ReadFile(f.KeyPath)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(f.KeyPath), 0o700); err != nil {
			return nil, err
		}
		k := make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			return nil, err
		}
		fh, err := os.OpenFile(f.KeyPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return nil, err
		}
		if _, err := fh.Write(k); err != nil {
			fh.Close()
			return nil, err
		}
		return k, fh.Close()
	}
	if err != nil {
		return nil, err
	}
	fi, err := os.Lstat(f.KeyPath)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || (runtime.GOOS != "windows" && fi.Mode().Perm()&0o077 != 0) {
		return nil, fmt.Errorf("secrets: %s must be a plain file with mode 600", f.KeyPath)
	}
	if len(b) != 32 {
		return nil, errors.New("secrets: the key file is damaged")
	}
	return b, nil
}

func (f *FileStore) aead() (cipher.AEAD, error) {
	k, err := f.key()
	if err != nil {
		return nil, err
	}
	blk, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

// Get returns a value. Errors never contain the value.
func (f *FileStore) Get(name string) (string, error) {
	var st fileState
	if err := store.Load(f.Path, &st); err != nil {
		return "", err
	}
	s, ok := st.Secrets[name]
	if !ok {
		return "", ErrNotFound
	}
	a, err := f.aead()
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(s.Value)
	if err != nil || len(raw) < a.NonceSize() {
		return "", errors.New("secrets: stored value is damaged")
	}
	// The name is bound as additional data, so a value cannot be moved to another name.
	plain, err := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(name))
	if err != nil {
		return "", errors.New("secrets: stored value could not be opened")
	}
	return string(plain), nil
}

// Set stores or replaces a value.
func (f *FileStore) Set(name, value string) error {
	if !nameRe.MatchString(name) {
		return errors.New("secrets: bad name")
	}
	if value == "" || len(value) > maxValue {
		return errors.New("secrets: bad value")
	}
	a, err := f.aead()
	if err != nil {
		return err
	}
	nonce := make([]byte, a.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	out := a.Seal(nonce, nonce, []byte(value), []byte(name))
	return store.Update(f.Path, func(st *fileState) error {
		if st.Secrets == nil {
			st.Secrets = map[string]sealed{}
		}
		st.Secrets[name] = sealed{Value: base64.StdEncoding.EncodeToString(out), Masked: Mask(value), UpdatedAt: f.now().UTC()}
		return nil
	})
}

// Delete removes a value. A missing name is not an error.
func (f *FileStore) Delete(name string) error {
	return store.Update(f.Path, func(st *fileState) error {
		delete(st.Secrets, name)
		return nil
	})
}

// List returns names and masked values only.
func (f *FileStore) List() ([]Info, error) {
	var st fileState
	if err := store.Load(f.Path, &st); err != nil {
		return nil, err
	}
	out := make([]Info, 0, len(st.Secrets))
	for n, s := range st.Secrets {
		out = append(out, Info{Name: n, Masked: s.Masked, UpdatedAt: s.UpdatedAt})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

var _ Store = (*FileStore)(nil)
