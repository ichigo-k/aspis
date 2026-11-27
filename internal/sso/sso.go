// Package sso is sign-in with the owner's own GitHub or Google app.
//
// The owner supplies an OAuth client ID and secret (the secret goes only to the
// secret store). A stranger then runs `asp login`, which uses the OAuth device
// flow through aspd's enrollment endpoint. If the provider says who they are
// and the allow list lets them in, aspd issues a 12-hour SSH certificate for
// their member account. Default deny: no matching allow entry, no access.
package sso

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"aspis/internal/auditlog"
	"aspis/internal/members"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/store"
	"aspis/internal/svc"
)

// CertTTL is how long a sign-in certificate lives.
const CertTTL = 12 * time.Hour

// Limits for sign-ins that are in progress.
const (
	maxPending      = 50
	maxPendingPerIP = 5
	maxHandleLife   = 15 * time.Minute
	maxAllowRules   = 200
)

var (
	githubNameRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,37}[A-Za-z0-9])?$`)
	teamRe       = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
	domainRe     = regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	emailRe      = regexp.MustCompile(`^[^\s@<>"',;]{1,64}@[a-z0-9.-]{1,190}\.[a-z]{2,}$`)
	clientIDRe   = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,200}$`)
)

// Providers lists the supported provider names.
var providerNames = []string{"github", "google"}

type providerCfg struct {
	ClientID string `json:"client_id"`
}

// config is <state>/sso.json. It holds no secrets.
type config struct {
	GitHub providerCfg        `json:"github"`
	Google providerCfg        `json:"google"`
	Allow  []model.AllowEntry `json:"allow"`
}

func (c *config) provider(name string) *providerCfg {
	switch name {
	case "github":
		return &c.GitHub
	case "google":
		return &c.Google
	}
	return nil
}

func secretName(provider string) string { return "sso." + provider + ".client_secret" }

// Service holds the sign-in logic.
type Service struct {
	D         *svc.Deps
	Path      string
	Providers map[string]Provider
	// ResolveUser turns a GitHub login into its numeric id when a github:<user>
	// rule is added. Tests replace it.
	ResolveUser func(ctx context.Context, login string) (string, error)

	mu      sync.Mutex
	pending map[string]*login
}

// NewService builds a Service with the real providers.
func NewService(d *svc.Deps, path string) *Service {
	return &Service{D: d, Path: path, Providers: map[string]Provider{"github": github{}, "google": google{}}, ResolveUser: members.GitHubUserID, pending: map[string]*login{}}
}

func (s *Service) log(e auditlog.Event) {
	if s.D.Log != nil {
		e.Time = s.D.Time().UTC()
		_ = s.D.Log.Log(e)
	}
}

func (s *Service) load() (config, error) {
	var c config
	err := store.Load(s.Path, &c)
	return c, err
}

// configured reports whether a client ID and a secret are both stored.
func (s *Service) configured(c config, provider string) bool {
	p := c.provider(provider)
	if p == nil || p.ClientID == "" || s.D.Secrets == nil {
		return false
	}
	v, err := s.D.Secrets.Get(secretName(provider))
	return err == nil && v != ""
}

// ParseRule validates an allow rule: github:<user>, github-org:<org>[/<team>]
// or google:@<domain>. The value is returned lowercase.
func ParseRule(rule string) (model.AllowKind, string, error) {
	bad := func(why string) error {
		return rpc.Errorf(rpc.CodeInvalid, "bad rule: %s (use github:<user>, github-org:<org>[/<team>] or google:@<domain>)", why)
	}
	rule = strings.TrimSpace(rule)
	i := strings.Index(rule, ":")
	if i < 0 {
		return "", "", bad("missing kind")
	}
	kind, v := rule[:i], rule[i+1:]
	switch kind {
	case "github":
		if !githubNameRe.MatchString(v) {
			return "", "", bad("not a GitHub user name")
		}
		return model.AllowGitHubUser, strings.ToLower(v), nil
	case "github-org":
		org, team, hasTeam := strings.Cut(v, "/")
		if !githubNameRe.MatchString(org) || (hasTeam && !teamRe.MatchString(team)) {
			return "", "", bad("not a GitHub organization or team")
		}
		return model.AllowGitHubOrg, strings.ToLower(v), nil
	case "google":
		if !strings.HasPrefix(v, "@") || !domainRe.MatchString(strings.ToLower(v[1:])) {
			return "", "", bad("use google:@<domain>")
		}
		return model.AllowGoogleDomain, strings.ToLower(v[1:]), nil
	}
	return "", "", bad("unknown kind")
}

type configureReq struct {
	Provider     string `json:"provider"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

// Configure stores a provider's client ID (in sso.json) and secret (secret store only).
func (s *Service) Configure(c rpc.Caller, q configureReq) error {
	if q.Provider != "github" && q.Provider != "google" {
		return rpc.Errorf(rpc.CodeInvalid, "provider must be github or google")
	}
	q.ClientID, q.ClientSecret = strings.TrimSpace(q.ClientID), strings.TrimSpace(q.ClientSecret)
	if !clientIDRe.MatchString(q.ClientID) {
		return rpc.Errorf(rpc.CodeInvalid, "bad client ID")
	}
	if q.ClientSecret == "" || len(q.ClientSecret) > 512 || strings.ContainsAny(q.ClientSecret, "\r\n\x00") {
		return rpc.Errorf(rpc.CodeInvalid, "bad client secret")
	}
	if s.D.Secrets == nil {
		return rpc.Errorf(rpc.CodeInternal, "the secret store is not available")
	}
	if err := s.D.Secrets.Set(secretName(q.Provider), q.ClientSecret); err != nil {
		return rpc.Errorf(rpc.CodeInternal, "could not store the secret")
	}
	err := store.Update(s.Path, func(c *config) error {
		c.provider(q.Provider).ClientID = q.ClientID
		return nil
	})
	if err != nil {
		return rpc.Errorf(rpc.CodeInternal, "could not save the settings")
	}
	s.log(auditlog.Event{Type: auditlog.TypeSettings, Actor: c.Username, Detail: map[string]string{"setting": "sso", "provider": q.Provider}})
	return nil
}

// AddRule adds or updates an allow rule.
func (s *Service) AddRule(c rpc.Caller, rule, role string) error {
	r, err := model.ParseRole(role)
	if err != nil {
		return rpc.Errorf(rpc.CodeInvalid, "%v", err)
	}
	if r == model.RoleAdmin && !c.Owner {
		return rpc.Errorf(rpc.CodeForbidden, "only the server owner can allow people as admin")
	}
	kind, value, err := ParseRule(rule)
	if err != nil {
		return err
	}
	// A GitHub user rule is pinned to the numeric id the login has right now.
	var ghID string
	if kind == model.AllowGitHubUser {
		if s.ResolveUser == nil {
			return rpc.Errorf(rpc.CodeInternal, "GitHub lookup is not available")
		}
		if ghID, err = s.ResolveUser(context.Background(), value); err != nil {
			return rpc.Errorf(rpc.CodeInvalid, "could not find GitHub user %q: %v", value, err)
		}
	}
	err = store.Update(s.Path, func(cfg *config) error {
		for i, e := range cfg.Allow {
			if e.Kind == kind && e.Value == value {
				if e.Role == model.RoleAdmin && !c.Owner {
					return rpc.Errorf(rpc.CodeForbidden, "only the server owner can change an admin rule")
				}
				cfg.Allow[i].Role = r
				cfg.Allow[i].ID = ghID
				return nil
			}
		}
		if len(cfg.Allow) >= maxAllowRules {
			return rpc.Errorf(rpc.CodeInvalid, "too many allow rules")
		}
		cfg.Allow = append(cfg.Allow, model.AllowEntry{Kind: kind, Value: value, Role: r, ID: ghID})
		return nil
	})
	if err != nil {
		return err
	}
	s.log(auditlog.Event{Type: auditlog.TypeSettings, Actor: c.Username, Detail: map[string]string{
		"setting": "allow_add", "kind": string(kind), "value": value, "role": string(r)}})
	if r == model.RoleAdmin {
		s.D.Alert(context.Background(), model.Alert{Kind: model.AlertRoleAdmin, Summary: "sign-in rule " + string(kind) + ":" + value + " now gives admin"})
	}
	return nil
}

// RemoveRule removes an allow rule. People who already joined stay members;
// use members revoke for them.
func (s *Service) RemoveRule(c rpc.Caller, rule string) error {
	kind, value, err := ParseRule(rule)
	if err != nil {
		return err
	}
	err = store.Update(s.Path, func(cfg *config) error {
		for i, e := range cfg.Allow {
			if e.Kind == kind && e.Value == value {
				if e.Role == model.RoleAdmin && !c.Owner {
					return rpc.Errorf(rpc.CodeForbidden, "only the server owner can remove an admin rule")
				}
				cfg.Allow = append(cfg.Allow[:i], cfg.Allow[i+1:]...)
				return nil
			}
		}
		return rpc.Errorf(rpc.CodeNotFound, "no such rule")
	})
	if err != nil {
		return err
	}
	s.log(auditlog.Event{Type: auditlog.TypeSettings, Actor: c.Username, Detail: map[string]string{
		"setting": "allow_remove", "kind": string(kind), "value": value}})
	return nil
}

// Rules lists allow rules.
func (s *Service) Rules() ([]model.AllowEntry, error) {
	c, err := s.load()
	if err != nil {
		return nil, err
	}
	out := append([]model.AllowEntry{}, c.Allow...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Value < out[j].Value
	})
	return out, nil
}

// Register installs the RPC methods and the enrollment handlers.
func (s *Service) Register() {
	d := s.D
	d.RPC.Register(rpc.Method{Name: "sso.configure", Perm: model.PermSettings,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var q configureReq
			if err := rpc.Decode(p, &q); err != nil {
				return nil, err
			}
			return map[string]any{}, s.Configure(c, q)
		}})
	d.RPC.Register(rpc.Method{Name: "sso.status", Perm: model.PermSettings,
		Handler: func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
			c, err := s.load()
			if err != nil {
				return nil, err
			}
			type st struct {
				Provider   string `json:"provider"`
				Configured bool   `json:"configured"`
			}
			out := []st{}
			for _, n := range providerNames {
				out = append(out, st{n, s.configured(c, n)})
			}
			return map[string]any{"providers": out}, nil
		}})
	type ruleReq struct {
		Rule string `json:"rule"`
		Role string `json:"role,omitempty"`
	}
	d.RPC.Register(rpc.Method{Name: "allow.add", Perm: model.PermMembers,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var q ruleReq
			if err := rpc.Decode(p, &q); err != nil {
				return nil, err
			}
			return map[string]any{}, s.AddRule(c, q.Rule, q.Role)
		}})
	d.RPC.Register(rpc.Method{Name: "allow.remove", Perm: model.PermMembers,
		Handler: func(_ context.Context, c rpc.Caller, p json.RawMessage) (any, error) {
			var q ruleReq
			if err := rpc.Decode(p, &q); err != nil {
				return nil, err
			}
			return map[string]any{}, s.RemoveRule(c, q.Rule)
		}})
	d.RPC.Register(rpc.Method{Name: "allow.list", Perm: model.PermMembers,
		Handler: func(context.Context, rpc.Caller, json.RawMessage) (any, error) {
			l, err := s.Rules()
			return map[string]any{"entries": l}, err
		}})
	d.RegisterEnroll("login.start", func(ctx context.Context, r svc.EnrollRequest) (any, error) {
		var q struct {
			Provider string `json:"provider"`
		}
		if err := json.Unmarshal(r.Params, &q); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalid, "bad request")
		}
		return s.Start(ctx, r.IP, q.Provider)
	})
	d.RegisterEnroll("login.poll", func(ctx context.Context, r svc.EnrollRequest) (any, error) {
		var q struct {
			Handle string `json:"handle"`
			PubKey string `json:"pubkey"`
		}
		if err := json.Unmarshal(r.Params, &q); err != nil {
			return nil, rpc.Errorf(rpc.CodeInvalid, "bad request")
		}
		return s.Poll(ctx, r.IP, q.Handle, q.PubKey)
	})
}

func init() {
	svc.Register(svc.Component{
		Name:  "sso",
		Order: 50,
		Init: func(d *svc.Deps) error {
			NewService(d, d.Path("sso.json")).Register()
			return nil
		},
	})
}
