// Package update tells the user when a newer release exists. It never
// replaces a binary: it only checks, remembers, and prints a hint.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// LatestURL is the GitHub API address of the newest release.
	LatestURL = "https://api.github.com/repos/ichigo-k/aspis-releases/releases/latest"
	// ReleasesURL is the page people can open to download by hand.
	ReleasesURL = "https://github.com/ichigo-k/aspis-releases/releases/latest"
	// EnvOff turns the check off when set to 1.
	EnvOff = "ASPIS_NO_UPDATE_CHECK"

	interval = 24 * time.Hour
	timeout  = 2 * time.Second
)

// Checker looks up the latest release, at most once per 24 hours.
type Checker struct {
	URL       string       // LatestURL when empty
	Client    *http.Client // a client with a 2s timeout when nil
	CacheFile string       // where the last answer is kept
	Now       func() time.Time
}

type cache struct {
	CheckedAt time.Time `json:"checked_at"`
	Latest    string    `json:"latest"`
}

// Disabled reports whether the user turned the check off.
func Disabled() bool { return os.Getenv(EnvOff) == "1" }

// CacheFile returns the cache path for name inside the user config dir, or "".
func CacheFile(name string) string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "aspis", name)
}

// Latest returns the newest release tag. A fresh cache is used without any
// network call. Any failure returns an error; callers should stay silent.
func (c *Checker) Latest(ctx context.Context) (string, error) {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	var old cache
	if b, err := os.ReadFile(c.CacheFile); err == nil && json.Unmarshal(b, &old) == nil {
		if old.Latest != "" && now().Sub(old.CheckedAt) < interval && !now().Before(old.CheckedAt) {
			return old.Latest, nil
		}
	}
	tag, err := c.fetch(ctx)
	if err != nil {
		return "", err
	}
	if c.CacheFile != "" {
		if b, err := json.Marshal(cache{CheckedAt: now(), Latest: tag}); err == nil {
			if os.MkdirAll(filepath.Dir(c.CacheFile), 0o700) == nil {
				_ = os.WriteFile(c.CacheFile, b, 0o600)
			}
		}
	}
	return tag, nil
}

func (c *Checker) fetch(ctx context.Context) (string, error) {
	url := c.URL
	if url == "" {
		url = LatestURL
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("update check: HTTP %d", resp.StatusCode)
	}
	var body struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return "", err
	}
	if body.Tag == "" {
		return "", fmt.Errorf("update check: no tag in answer")
	}
	return body.Tag, nil
}

// Newer reports whether latest is a higher version than current.
// "dev" or anything that is not like 1.2.3 is never "older".
func Newer(current, latest string) bool {
	c, ok1 := parse(current)
	l, ok2 := parse(latest)
	if !ok1 || !ok2 {
		return false
	}
	for i := range c {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func parse(v string) ([3]int, bool) {
	var out [3]int
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// Notice is the one-line message printed to stderr.
func Notice(tool, current, latest string) string {
	return fmt.Sprintf("%s %s is out (you have %s). Run: asp update",
		tool, strings.TrimPrefix(latest, "v"), strings.TrimPrefix(current, "v"))
}

// IsTerminal reports whether w is an interactive terminal.
func IsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// Method names how a binary was installed.
type Method string

const (
	Brew   Method = "brew"
	Scoop  Method = "scoop"
	Script Method = "script"
)

// DetectMethod guesses the install method from the binary's path.
func DetectMethod(exe string) Method {
	p := strings.ToLower(strings.ReplaceAll(exe, `\`, "/"))
	switch {
	case strings.Contains(p, "/cellar/"), strings.Contains(p, "/homebrew/"), strings.Contains(p, "/linuxbrew/"):
		return Brew
	case strings.Contains(p, "/scoop/"):
		return Scoop
	}
	return Script
}

// UpgradeCommand returns the command that upgrades tool ("asp" or "aspd").
func UpgradeCommand(m Method, tool, goos string) string {
	switch m {
	case Brew:
		return "brew upgrade " + tool
	case Scoop:
		return "scoop update " + tool
	}
	flag := ""
	if tool == "aspd" {
		flag = " -s -- --server"
	}
	if goos == "windows" {
		if tool == "aspd" {
			return "& ([scriptblock]::Create((irm https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.ps1))) -Server"
		}
		return "irm https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.ps1 | iex"
	}
	return "curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh | sh" + flag
}
