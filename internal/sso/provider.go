package sso

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Provider is one sign-in provider's OAuth device flow. The real ones talk to
// GitHub and Google; tests use a fake.
type Provider interface {
	// Start begins a device flow. needOrg asks for the extra scope that
	// lets the server read organization membership.
	Start(ctx context.Context, clientID string, needOrg bool) (*Device, error)
	// Poll asks once whether the person finished. It returns the access
	// token, or ErrPending, ErrSlowDown, ErrDenied or ErrExpired.
	Poll(ctx context.Context, clientID, clientSecret, deviceCode string) (token string, err error)
	// Identity says who the token belongs to.
	Identity(ctx context.Context, token string) (*Identity, error)
	// InOrg reports active membership of org (and team when not empty).
	InOrg(ctx context.Context, token, login, org, team string) (bool, error)
}

// Device is what a provider returns when a flow starts. DeviceCode is secret
// and never leaves the server.
type Device struct {
	DeviceCode      string
	UserCode        string
	VerificationURI string
	Interval        int // seconds
	ExpiresIn       int // seconds
}

// Identity is a verified person.
type Identity struct {
	ID       string // "github:<numeric id>" or "google:alice@example.com" (lowercase)
	Login    string // github login, or the email address
	NameHint string
	Domain   string // google: the hosted domain; empty for a personal account
	Verified bool   // google: email_verified
}

// Poll outcomes that are not a token.
var (
	ErrPending  = errors.New("authorization pending")
	ErrSlowDown = errors.New("slow down")
	ErrDenied   = errors.New("sign-in was refused")
	ErrExpired  = errors.New("sign-in expired")
)

// Provider endpoints. Variables so tests can point them at httptest servers.
var (
	GitHubLoginBase   = "https://github.com"
	GitHubAPIBase     = "https://api.github.com"
	GoogleDeviceURL   = "https://oauth2.googleapis.com/device/code"
	GoogleTokenURL    = "https://oauth2.googleapis.com/token"
	GoogleUserinfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
)

const (
	httpTimeout  = 10 * time.Second
	maxRespBytes = 1 << 20
)

// allowInsecureHTTP is for tests only: it lets the provider calls use http://.
var allowInsecureHTTP = false

var httpClient = &http.Client{
	Timeout: httpTimeout,
	// Never follow a redirect: a provider answer must come from the URL we chose.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// errNoDetail keeps URLs, bodies and secrets out of error text.
var errUnreachable = errors.New("could not reach the sign-in provider")

// call sends one request and decodes a JSON answer into out. Errors never
// contain the URL, the request body or the response body.
func call(ctx context.Context, method, rawURL string, form url.Values, bearer string, out any) (int, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && !(allowInsecureHTTP && u.Scheme == "http")) {
		return 0, errors.New("sign-in provider URL must be https")
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return 0, errUnreachable
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "aspd")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, errUnreachable
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes+1))
	if err != nil || len(b) > maxRespBytes {
		return resp.StatusCode, errUnreachable
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return resp.StatusCode, fmt.Errorf("unexpected answer from the sign-in provider (HTTP %d)", resp.StatusCode)
		}
	}
	return resp.StatusCode, nil
}

type deviceAnswer struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	VerificationURL string `json:"verification_url"` // Google's spelling
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
	Error           string `json:"error"`
}

var errCodeRe = regexp.MustCompile(`^[a-z_]{1,40}$`)

func providerError(code string) error {
	if errCodeRe.MatchString(code) {
		return fmt.Errorf("the sign-in provider refused: %s", code)
	}
	return errors.New("the sign-in provider refused the request")
}

func startDevice(ctx context.Context, deviceURL string, form url.Values) (*Device, error) {
	var a deviceAnswer
	status, err := call(ctx, http.MethodPost, deviceURL, form, "", &a)
	if err != nil {
		return nil, err
	}
	if a.Error != "" || status != http.StatusOK {
		return nil, providerError(a.Error)
	}
	uri := a.VerificationURI
	if uri == "" {
		uri = a.VerificationURL
	}
	if a.DeviceCode == "" || a.UserCode == "" || len(a.UserCode) > 64 || !strings.HasPrefix(uri, "https://") || len(uri) > 300 {
		return nil, errors.New("unexpected answer from the sign-in provider")
	}
	if a.Interval < 1 {
		a.Interval = 5
	}
	if a.ExpiresIn < 1 {
		a.ExpiresIn = 900
	}
	return &Device{DeviceCode: a.DeviceCode, UserCode: a.UserCode, VerificationURI: uri, Interval: a.Interval, ExpiresIn: a.ExpiresIn}, nil
}

type tokenAnswer struct {
	AccessToken string `json:"access_token"`
	Error       string `json:"error"`
}

func pollDevice(ctx context.Context, tokenURL string, form url.Values) (string, error) {
	var a tokenAnswer
	if _, err := call(ctx, http.MethodPost, tokenURL, form, "", &a); err != nil {
		return "", err
	}
	switch a.Error {
	case "":
		if a.AccessToken == "" {
			return "", errors.New("unexpected answer from the sign-in provider")
		}
		return a.AccessToken, nil
	case "authorization_pending":
		return "", ErrPending
	case "slow_down":
		return "", ErrSlowDown
	case "access_denied":
		return "", ErrDenied
	case "expired_token":
		return "", ErrExpired
	}
	return "", providerError(a.Error)
}

const deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
