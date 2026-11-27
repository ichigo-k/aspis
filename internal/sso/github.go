package sso

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type github struct{}

func (github) Start(ctx context.Context, clientID string, needOrg bool) (*Device, error) {
	scope := "read:user"
	if needOrg {
		scope += " read:org"
	}
	return startDevice(ctx, GitHubLoginBase+"/login/device/code", url.Values{"client_id": {clientID}, "scope": {scope}})
}

func (github) Poll(ctx context.Context, clientID, clientSecret, deviceCode string) (string, error) {
	return pollDevice(ctx, GitHubLoginBase+"/login/oauth/access_token", url.Values{
		"client_id": {clientID}, "client_secret": {clientSecret}, "device_code": {deviceCode}, "grant_type": {deviceGrant}})
}

func (github) Identity(ctx context.Context, token string) (*Identity, error) {
	var u struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	status, err := call(ctx, http.MethodGet, GitHubAPIBase+"/user", nil, token, &u)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK || u.ID <= 0 || !githubNameRe.MatchString(u.Login) {
		return nil, errors.New("could not read who you are from GitHub")
	}
	login := strings.ToLower(u.Login)
	// The numeric id never changes; the login can be renamed and then taken by someone else.
	return &Identity{ID: "github:" + strconv.FormatInt(u.ID, 10), Login: login, NameHint: login}, nil
}

func (github) InOrg(ctx context.Context, token, login, org, team string) (bool, error) {
	if !githubNameRe.MatchString(org) || !githubNameRe.MatchString(login) || (team != "" && !teamRe.MatchString(team)) {
		return false, nil
	}
	active, err := membershipActive(ctx, token, GitHubAPIBase+"/user/memberships/orgs/"+url.PathEscape(org))
	if err != nil || !active || team == "" {
		return active, err
	}
	return membershipActive(ctx, token, GitHubAPIBase+"/orgs/"+url.PathEscape(org)+"/teams/"+url.PathEscape(team)+"/memberships/"+url.PathEscape(login))
}

// membershipActive reads a GitHub membership object. 404 means not a member.
func membershipActive(ctx context.Context, token, u string) (bool, error) {
	var m struct {
		State string `json:"state"`
	}
	status, err := call(ctx, http.MethodGet, u, nil, token, &m)
	if status == http.StatusNotFound || status == http.StatusForbidden {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return status == http.StatusOK && m.State == "active", nil
}
