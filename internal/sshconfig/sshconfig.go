// Package sshconfig manages the servers saved by `asp add`.
//
// Servers live in their own file, <ssh dir>/aspis_config. The user's own
// ~/.ssh/config only gets one line added at the top: "Include aspis_config".
// That keeps asp from ever rewriting the user's hand-made entries, and plain
// `ssh <name>` keeps working without asp.
package sshconfig

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	managedFile = "aspis_config"
	includeLine = "Include " + managedFile
	backupFile  = "config.aspis.bak"
	header      = "# Managed by asp. Change it with `asp add` and `asp rm`.\n"
)

var (
	// ErrExists is returned by Add when the name is taken.
	ErrExists = errors.New("server already exists")
	// ErrNotFound is returned when a name is not saved.
	ErrNotFound = errors.New("no such server")

	nameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	hostRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,252}$`)
	userRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,31}$`)
)

// Server is one saved SSH destination.
type Server struct {
	Name string
	User string // may be empty: ssh then uses the local user name
	Host string
	Port int // 0 means the default (22)
}

// Target returns user@host[:port] for display.
func (s Server) Target() string {
	t := s.Host
	if s.User != "" {
		t = s.User + "@" + t
	}
	if s.Port != 0 {
		t += ":" + strconv.Itoa(s.Port)
	}
	return t
}

// ParseTarget splits "user@host" into its parts and checks both.
// Values are checked strictly because they are written into an ssh config file:
// no spaces, no newlines, and no leading "-" (which ssh would read as an option).
func ParseTarget(target string) (user, host string, err error) {
	host = target
	if i := strings.LastIndex(target, "@"); i >= 0 {
		user, host = target[:i], target[i+1:]
		if !userRe.MatchString(user) {
			return "", "", fmt.Errorf("bad user name %q", user)
		}
	}
	if !hostRe.MatchString(host) {
		return "", "", fmt.Errorf("bad host %q", host)
	}
	return user, host, nil
}

// ValidName reports whether name is safe to use as a Host alias.
func ValidName(name string) error {
	if !nameRe.MatchString(name) {
		return fmt.Errorf("bad server name %q (use letters, digits, . _ -; max 64)", name)
	}
	return nil
}

// Store reads and writes the managed file inside an ssh directory.
type Store struct {
	Dir string // usually ~/.ssh
}

func (s Store) path() string { return filepath.Join(s.Dir, managedFile) }

// List returns the saved servers sorted by name. A missing file is an empty list.
func (s Store) List() ([]Server, error) {
	f, err := os.Open(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var out []Server
	var cur *Server
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, _ := strings.Cut(line, " ")
		val = strings.TrimSpace(val)
		switch strings.ToLower(key) {
		case "host":
			out = append(out, Server{Name: val})
			cur = &out[len(out)-1]
		case "hostname":
			if cur != nil {
				cur.Host = val
			}
		case "user":
			if cur != nil {
				cur.User = val
			}
		case "port":
			if cur != nil {
				cur.Port, _ = strconv.Atoi(val)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Get returns one saved server.
func (s Store) Get(name string) (Server, error) {
	all, err := s.List()
	if err != nil {
		return Server{}, err
	}
	for _, v := range all {
		if v.Name == name {
			return v, nil
		}
	}
	return Server{}, fmt.Errorf("%w: %s", ErrNotFound, name)
}

// Add saves a server and makes sure ~/.ssh/config includes the managed file.
func (s Store) Add(v Server) error {
	if err := ValidName(v.Name); err != nil {
		return err
	}
	if v.User != "" && !userRe.MatchString(v.User) {
		return fmt.Errorf("bad user name %q", v.User)
	}
	if !hostRe.MatchString(v.Host) {
		return fmt.Errorf("bad host %q", v.Host)
	}
	if v.Port < 0 || v.Port > 65535 {
		return fmt.Errorf("bad port %d", v.Port)
	}
	all, err := s.List()
	if err != nil {
		return err
	}
	for _, e := range all {
		if e.Name == v.Name {
			return fmt.Errorf("%w: %s (run `asp rm %s` first)", ErrExists, v.Name, v.Name)
		}
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	if err := s.write(append(all, v)); err != nil {
		return err
	}
	return s.ensureInclude()
}

// Remove deletes a saved server.
func (s Store) Remove(name string) error {
	all, err := s.List()
	if err != nil {
		return err
	}
	kept := all[:0:0]
	for _, e := range all {
		if e.Name != name {
			kept = append(kept, e)
		}
	}
	if len(kept) == len(all) {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return s.write(kept)
}

func (s Store) write(all []Server) error {
	sort.Slice(all, func(i, j int) bool { return all[i].Name < all[j].Name })
	var b strings.Builder
	b.WriteString(header)
	for _, v := range all {
		fmt.Fprintf(&b, "\nHost %s\n    HostName %s\n", v.Name, v.Host)
		if v.User != "" {
			fmt.Fprintf(&b, "    User %s\n", v.User)
		}
		if v.Port != 0 {
			fmt.Fprintf(&b, "    Port %d\n", v.Port)
		}
	}
	return writeFileAtomic(s.path(), []byte(b.String()), 0o600)
}

// ensureInclude adds "Include aspis_config" to the top of the user's ssh config.
// Include must come before any Host or Match line to apply to every host.
// The original file is copied to config.aspis.bak the first time it is changed.
func (s Store) ensureInclude() error {
	cfg := filepath.Join(s.Dir, "config")
	old, err := os.ReadFile(cfg)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, line := range strings.Split(string(old), "\n") {
		if strings.EqualFold(strings.TrimSpace(line), includeLine) {
			return nil
		}
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(cfg); err == nil {
		mode = st.Mode().Perm()
		bak := filepath.Join(s.Dir, backupFile)
		if _, err := os.Stat(bak); errors.Is(err, os.ErrNotExist) {
			if err := writeFileAtomic(bak, old, mode); err != nil {
				return fmt.Errorf("backup ssh config: %w", err)
			}
		}
	}
	return writeFileAtomic(cfg, append([]byte(includeLine+"\n\n"), old...), mode)
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".asp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
