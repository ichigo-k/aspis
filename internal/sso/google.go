package sso

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

type google struct{}

func (google) Start(ctx context.Context, clientID string, _ bool) (*Device, error) {
	return startDevice(ctx, GoogleDeviceURL, url.Values{"client_id": {clientID}, "scope": {"openid email profile"}})
}

func (google) Poll(ctx context.Context, clientID, clientSecret, deviceCode string) (string, error) {
	return pollDevice(ctx, GoogleTokenURL, url.Values{
		"client_id": {clientID}, "client_secret": {clientSecret}, "device_code": {deviceCode}, "grant_type": {deviceGrant}})
}

func (google) Identity(ctx context.Context, token string) (*Identity, error) {
	var u struct {
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
		HD            string `json:"hd"`
	}
	status, err := call(ctx, http.MethodGet, GoogleUserinfoURL, nil, token, &u)
	if err != nil {
		return nil, err
	}
	email := strings.ToLower(strings.TrimSpace(u.Email))
	if status != http.StatusOK || !emailRe.MatchString(email) {
		return nil, errors.New("could not read who you are from Google")
	}
	// bob+anything@corp.com is the same mailbox as bob@corp.com. Use one identity
	// for all of them, so a revoke or ban cannot be dodged with a plus-address.
	local, domain, _ := strings.Cut(email, "@")
	local, _, _ = strings.Cut(local, "+")
	if local == "" {
		return nil, errors.New("could not read who you are from Google")
	}
	return &Identity{
		ID: "google:" + local + "@" + domain, Login: email, NameHint: local,
		Domain: strings.ToLower(u.HD), Verified: u.EmailVerified,
	}, nil
}

// InOrg is GitHub-only.
func (google) InOrg(context.Context, string, string, string, string) (bool, error) {
	return false, nil
}
