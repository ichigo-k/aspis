// Package svc is aspd's service container: the shared dependencies handed to
// every server-side component, and the component registry.
//
// Lifecycle: aspd builds Deps, calls every component's Init (register RPC
// methods, install hooks), then starts every component's Run in a goroutine.
// Components talk to each other only through the hook interfaces below, so
// none imports another.
package svc

import (
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"aspis/internal/auditlog"
	"aspis/internal/ca"
	"aspis/internal/mailer"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/secrets"
)

// AlertSink delivers alerts (terminal notice queue, email, webhook).
type AlertSink interface {
	Emit(ctx context.Context, a model.Alert) error
}

// Directory resolves unix users to members. Installed by the members component.
type Directory interface {
	// Lookup returns the member for a unix user. Expired members must be
	// returned with ok=false (default deny).
	Lookup(username string) (m *model.Member, ok bool)
	// AdminIPs are the current source IPs of admins' live sessions.
	AdminIPs() []string
}

// Shield is installed by the shield component.
type Shield interface {
	// RecordFailure counts a failed auth-like attempt (bad invite code, bad
	// login) toward the auto-block threshold.
	RecordFailure(ip, reason string)
	// Blocked reports whether ip is currently blocked.
	Blocked(ip string) bool
}

// GuestAttach describes a guest joining someone else's live session (Phase 2).
type GuestAttach struct {
	Owner    string // unix user that owns the session
	Session  string
	Guest    string // display name used for attribution ("<guest> ran: <cmd>")
	ReadOnly bool
	Cols     int
	Rows     int
}

// Sessions is installed by the session component.
type Sessions interface {
	// List returns owner's sessions ("" lists everyone's; admin views only).
	List(owner string) ([]model.SessionInfo, error)
	// Exists reports whether owner has a live session with that name.
	Exists(owner, session string) bool
	// AttachGuest bridges rw to the session's terminal until ctx ends, rw
	// closes, or the guest is kicked. Guest input is dropped when ReadOnly.
	// The keeper writes "<guest> ran: <command>" to the terminal and to the
	// activity log (TypeCommand) whenever a guest submits a line.
	AttachGuest(ctx context.Context, g GuestAttach, rw io.ReadWriter) error
	// KickGuest disconnects every attachment by guest from the session.
	KickGuest(owner, session, guest string) error
	// SetGuestsOpen(false) makes the session refuse every guest, attached or
	// not, until SetGuestsOpen(true). Unshare uses it; a new share reopens.
	SetGuestsOpen(owner, session string, open bool) error
	// Guests lists guests currently attached to the session.
	Guests(owner, session string) []string
}

// Deps is shared by all components. Hook fields may be nil until set in Init.
type Deps struct {
	StateDir   string // e.g. /var/lib/aspd
	ServerName string // hostname shown in alerts
	Log        *auditlog.Logger
	RPC        *rpc.Server
	Secrets    secrets.Store
	Now        func() time.Time
	// Owners are the unix users with owner rights. No member may be given one of these names.
	Owners []string

	Alerts    AlertSink
	Directory Directory
	Shield    Shield
	Sessions  Sessions
	// CA signs short-lived SSH user certs (set by aspd before Init).
	CA *ca.CA
	// Mailer returns the configured mailer or mailer.ErrNotConfigured.
	Mailer func() (mailer.Mailer, error)
	// EnrollPin returns the enrollment endpoint's TLS fingerprint (hex SHA-256
	// of its certificate) and its TCP port, or "" when the endpoint is off.
	// Set by the enroll component; invites bundle it so clients can pin it.
	EnrollPin func() (fingerprint string, port int)
	// HostKey returns this server's SSH host public key (authorized_keys
	// format) so a guest can verify the server, or "" if unknown.
	HostKey func() string

	enrollMu sync.Mutex
	enroll   map[string]EnrollHandler
}

// EnrollRequest is what the enrollment endpoint hands a handler. IP is the
// peer address as the server saw it, never a value the client sent.
type EnrollRequest struct {
	Kind   string          `json:"kind"`
	Params json.RawMessage `json:"params"`
	IP     string          `json:"-"`
}

// EnrollHandler serves one kind of enrollment ("share", later "invite").
type EnrollHandler func(ctx context.Context, r EnrollRequest) (any, error)

// RegisterEnroll adds a handler for kind. Call it from Init.
func (d *Deps) RegisterEnroll(kind string, h EnrollHandler) {
	d.enrollMu.Lock()
	defer d.enrollMu.Unlock()
	if d.enroll == nil {
		d.enroll = map[string]EnrollHandler{}
	}
	if _, dup := d.enroll[kind]; dup {
		panic("svc: duplicate enroll kind " + kind)
	}
	d.enroll[kind] = h
}

// Enroll runs the handler for r.Kind; ok is false if there is none.
func (d *Deps) Enroll(ctx context.Context, r EnrollRequest) (res any, ok bool, err error) {
	d.enrollMu.Lock()
	h := d.enroll[r.Kind]
	d.enrollMu.Unlock()
	if h == nil {
		return nil, false, nil
	}
	res, err = h(ctx, r)
	return res, true, err
}

// Path joins name under StateDir.
func (d *Deps) Path(name ...string) string {
	return filepath.Join(append([]string{d.StateDir}, name...)...)
}

// Time returns d.Now() or time.Now().
func (d *Deps) Time() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// Alert emits a through Alerts if set; it fills Time and Server.
func (d *Deps) Alert(ctx context.Context, a model.Alert) {
	if a.Time.IsZero() {
		a.Time = d.Time().UTC()
	}
	if a.Server == "" {
		a.Server = d.ServerName
	}
	_ = d.Log.Log(auditlog.Event{Type: auditlog.TypeAlert, Detail: map[string]string{"kind": string(a.Kind), "summary": a.Summary}})
	if d.Alerts != nil {
		_ = d.Alerts.Emit(ctx, a)
	}
}

// RecordFailure forwards to Shield if installed.
func (d *Deps) RecordFailure(ip, reason string) {
	if d.Shield != nil && ip != "" {
		d.Shield.RecordFailure(ip, reason)
	}
}

// GetMailer returns the mailer or ErrNotConfigured.
func (d *Deps) GetMailer() (mailer.Mailer, error) {
	if d.Mailer == nil {
		return nil, mailer.ErrNotConfigured
	}
	return d.Mailer()
}

// Component is one server-side feature area.
type Component struct {
	Name  string
	Order int                                      // Init order, low first (members=10, secrets/mail/alerts=0, others=50)
	Init  func(d *Deps) error                      // register RPC methods, install hooks
	Run   func(ctx context.Context, d *Deps) error // optional long-running work; return on ctx.Done
}

var components []Component

// Register adds a component (call from init()).
func Register(c Component) { components = append(components, c) }

// Components returns registered components in Init order.
func Components() []Component {
	out := append([]Component(nil), components...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out
}

// Subcommand is an extra `aspd <name>` mode (e.g. a session host, a guest shell).
type Subcommand struct {
	Name    string
	Summary string
	Run     func(ctx context.Context, args []string) error
}

var subcommands = map[string]Subcommand{}

// RegisterSubcommand adds an `aspd <name>` mode.
func RegisterSubcommand(s Subcommand) {
	if _, dup := subcommands[s.Name]; dup {
		panic("svc: duplicate subcommand " + s.Name)
	}
	subcommands[s.Name] = s
}

// LookupSubcommand finds an `aspd <name>` mode.
func LookupSubcommand(name string) (Subcommand, bool) { s, ok := subcommands[name]; return s, ok }

// Subcommands lists all registered subcommands sorted by name.
func Subcommands() []Subcommand {
	out := make([]Subcommand, 0, len(subcommands))
	for _, s := range subcommands {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
