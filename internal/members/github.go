package members

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// githubBase is a variable so tests can point it at a local server.
var (
	githubBase    = "https://github.com"
	githubAPIBase = "https://api.github.com"
)

const githubMaxBody = 64 << 10

// githubKeys fetches https://github.com/<user>.keys and returns its lines.
func githubKeys(ctx context.Context, user string) ([]string, error) {
	if !githubRe.MatchString(user) {
		return nil, errors.New("bad GitHub name")
	}
	base, err := url.Parse(githubBase)
	if err != nil {
		return nil, err
	}
	if base.Scheme != "https" && !isLoopback(base.Hostname()) {
		return nil, errors.New("GitHub keys must be fetched over https")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String()+"/"+user+".keys", nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(r *http.Request, _ []*http.Request) error {
			// Stay on the same host and https (loopback http is for tests only).
			if r.URL.Hostname() != base.Hostname() || (r.URL.Scheme != "https" && !isLoopback(r.URL.Hostname())) {
				return fmt.Errorf("refusing redirect to %s", r.URL.Host)
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, githubMaxBody+1))
	if err != nil {
		return nil, err
	}
	if len(body) > githubMaxBody {
		return nil, errors.New("GitHub answer is too large")
	}
	var lines []string
	for _, l := range strings.Split(string(body), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			lines = append(lines, l)
		}
	}
	return lines, nil
}

func isLoopback(h string) bool { return h == "127.0.0.1" || h == "localhost" || h == "::1" }

// GitHubUserID returns the stable numeric id of a GitHub login. Logins can be
// renamed or released and then taken by someone else; the id cannot.
func GitHubUserID(ctx context.Context, login string) (string, error) {
	if !githubRe.MatchString(login) {
		return "", errors.New("bad GitHub name")
	}
	base, err := url.Parse(githubAPIBase)
	if err != nil {
		return "", err
	}
	if base.Scheme != "https" && !isLoopback(base.Hostname()) {
		return "", errors.New("GitHub must be asked over https")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String()+"/users/"+login, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "aspd")
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New("could not reach GitHub")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %d", resp.StatusCode)
	}
	var u struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, githubMaxBody)).Decode(&u); err != nil || u.ID <= 0 || !strings.EqualFold(u.Login, login) {
		return "", errors.New("unexpected answer from GitHub")
	}
	return strconv.FormatInt(u.ID, 10), nil
}
