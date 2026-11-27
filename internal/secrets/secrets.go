// Package secrets stores server-side credentials (OAuth client secrets, mail
// API keys, SMTP passwords), encrypted at rest in a 0600 file.
//
// Values are write-only from the outside: List returns masked values only.
// Nothing in this package logs values.
package secrets

import (
	"errors"
	"time"
)

// ErrNotFound is returned by Get for unknown names.
var ErrNotFound = errors.New("secret not found")

// Info describes a stored secret without revealing it.
type Info struct {
	Name      string    `json:"name"`
	Masked    string    `json:"masked"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Store is the secret store contract.
type Store interface {
	Get(name string) (string, error)
	Set(name, value string) error
	Delete(name string) error
	List() ([]Info, error)
}

// Mask hides a secret, keeping at most the last 4 characters and only when
// the value is long enough that this reveals little.
func Mask(v string) string {
	r := []rune(v)
	switch {
	case len(r) == 0:
		return ""
	case len(r) < 12:
		return "••••••••"
	default:
		return "••••••••" + string(r[len(r)-4:])
	}
}
