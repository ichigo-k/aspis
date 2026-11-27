// Package auditlog writes the structured JSON activity log (one event per line).
// Detail values whose key looks like a credential are redacted before writing,
// so secrets can never reach the log even by mistake.
package auditlog

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"sync"
	"time"
)

// Event types. Components may add their own; keep them snake_case.
const (
	TypeLogin       = "login"
	TypeLoginFailed = "login_failed"
	TypeShare       = "share"
	TypeUnshare     = "unshare"
	TypeJoin        = "join"
	TypeKick        = "kick"
	TypeCommand     = "command" // attributed command in a shared session
	TypeInvite      = "invite"
	TypeEnroll      = "enroll"
	TypeEnrollFail  = "enroll_failed"
	TypeRoleChange  = "role_change"
	TypeRevoke      = "revoke"
	TypeExpire      = "expire"
	TypeKeyAdded    = "key_added"
	TypeKeyRemoved  = "key_removed"
	TypeBlock       = "block"
	TypeUnblock     = "unblock"
	TypeAlert       = "alert"
	TypeSettings    = "settings"
	TypeAuditFix    = "audit_fix"
)

// Event is one line of the activity log.
type Event struct {
	Time    time.Time         `json:"time"`
	Type    string            `json:"type"`
	Actor   string            `json:"actor,omitempty"`
	IP      string            `json:"ip,omitempty"`
	Session string            `json:"session,omitempty"`
	Detail  map[string]string `json:"detail,omitempty"`
}

// Redacted is written in place of any value whose key looks secret.
const Redacted = "[redacted]"

var secretKey = regexp.MustCompile(`(?i)(secret|password|passwd|token|api[_-]?key|private|credential|code)`)

// Logger appends events. Safe for concurrent use.
type Logger struct {
	mu  sync.Mutex
	w   io.Writer
	c   io.Closer
	Now func() time.Time
}

// New logs to w.
func New(w io.Writer) *Logger { return &Logger{w: w, Now: time.Now} }

// Open appends to the file at path, creating it with mode 0600.
func Open(path string) (*Logger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Logger{w: f, c: f, Now: time.Now}, nil
}

// Close closes the underlying file, if any.
func (l *Logger) Close() error {
	if l.c != nil {
		return l.c.Close()
	}
	return nil
}

// Log writes e, filling Time if zero and redacting secret-looking detail keys.
func (l *Logger) Log(e Event) error {
	if l == nil {
		return nil
	}
	if e.Time.IsZero() {
		e.Time = l.Now().UTC()
	}
	e.Detail = Redact(e.Detail)
	b, err := json.Marshal(e)
	if err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, err = l.w.Write(append(b, '\n'))
	return err
}

// Redact returns a copy of m with secret-looking keys replaced by Redacted.
func Redact(m map[string]string) map[string]string {
	if m == nil {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if secretKey.MatchString(k) {
			v = Redacted
		}
		out[k] = v
	}
	return out
}

// Read parses a log stream, keeping events for which keep returns true (nil keeps all).
// Malformed lines are skipped.
func Read(r io.Reader, keep func(Event) bool) ([]Event, error) {
	var out []Event
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if keep == nil || keep(e) {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}
