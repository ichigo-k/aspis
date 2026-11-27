// Package dash is Phase 4: the web dashboard aspd serves on the server's
// loopback address only.
//
// How a person gets in:
//
//  1. `asp dash <server>` calls dash.open over SSH. That RPC is checked like
//     any other (admins and owners only) and returns a one-time login token.
//  2. asp opens an SSH tunnel to 127.0.0.1:<port> and the browser goes to
//     /login?t=<token>. The token works once, for two minutes.
//  3. The server swaps it for a session cookie (HttpOnly, SameSite=Strict)
//     and a CSRF token. Every API call runs through the same RPC permission
//     checks as the command line, as the person who ran asp dash.
//
// Safety: the listener is always 127.0.0.1. Requests whose Host is not a
// loopback name are refused (stops DNS rebinding). Changes need POST, the
// CSRF header and a same-origin Origin. A revoked or demoted admin loses the
// dashboard at their next request.
package dash

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"aspis/internal/auditlog"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/store"
	"aspis/internal/svc"
)

// DefaultPort is the loopback port unless dash.json says otherwise.
const DefaultPort = 7480

const (
	tokenLife   = 2 * time.Minute
	sessionLife = 12 * time.Hour
	maxTokens   = 20
	maxSessions = 50
	maxBody     = 64 << 10
	cookieName  = "aspis_dash"
)

//go:embed web
var webFS embed.FS

// Config is <state>/dash.json.
type Config struct {
	Disabled bool `json:"disabled,omitempty"`
	Port     int  `json:"port,omitempty"`
}

func (c Config) port() int {
	if c.Port > 0 && c.Port < 65536 {
		return c.Port
	}
	return DefaultPort
}

type token struct {
	caller  rpc.Caller
	expires time.Time
}

type session struct {
	caller  rpc.Caller
	csrf    string
	expires time.Time
}

// Server is the dashboard.
type Server struct {
	D    *svc.Deps
	Port int

	mu       sync.Mutex
	tokens   map[string]token
	sessions map[string]*session
}

// New builds a Server.
func New(d *svc.Deps, port int) *Server {
	return &Server{D: d, Port: port, tokens: map[string]token{}, sessions: map[string]*session{}}
}

func randHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // the system random source failed; nothing safe to do
	}
	return hex.EncodeToString(b)
}

func (s *Server) now() time.Time { return s.D.Time() }

func (s *Server) log(e auditlog.Event) {
	if s.D.Log != nil {
		_ = s.D.Log.Log(e)
	}
}

func (s *Server) purgeLocked(now time.Time) {
	for k, t := range s.tokens {
		if !now.Before(t.expires) {
			delete(s.tokens, k)
		}
	}
	for k, v := range s.sessions {
		if !now.Before(v.expires) {
			delete(s.sessions, k)
		}
	}
}

// Open mints a one-time login token for c.
func (s *Server) Open(c rpc.Caller) (string, error) {
	if !c.Can(model.PermDashboard) {
		return "", rpc.Errorf(rpc.CodeForbidden, "the dashboard is for admins")
	}
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeLocked(now)
	if len(s.tokens) >= maxTokens {
		return "", rpc.Errorf(rpc.CodeForbidden, "too many dashboard links waiting; try again in two minutes")
	}
	t := randHex(32)
	s.tokens[t] = token{caller: c, expires: now.Add(tokenLife)}
	return t, nil
}

// redeem swaps a token for a new session (the token dies either way).
func (s *Server) redeem(t string) (string, *session, bool) {
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.purgeLocked(now)
	var found *token
	for k, v := range s.tokens {
		if subtle.ConstantTimeCompare([]byte(k), []byte(t)) == 1 {
			v := v
			found = &v
			delete(s.tokens, k)
			break
		}
	}
	if found == nil {
		return "", nil, false
	}
	if len(s.sessions) >= maxSessions { // drop the oldest
		var oldK string
		var old time.Time
		for k, v := range s.sessions {
			if oldK == "" || v.expires.Before(old) {
				oldK, old = k, v.expires
			}
		}
		delete(s.sessions, oldK)
	}
	id := randHex(32)
	ss := &session{caller: found.caller, csrf: randHex(16), expires: now.Add(sessionLife)}
	s.sessions[id] = ss
	return id, ss, true
}

// current returns the session for r, with the caller's role checked again,
// so a revoked or demoted admin is out at once.
func (s *Server) current(r *http.Request) (string, *session, bool) {
	ck, err := r.Cookie(cookieName)
	if err != nil || len(ck.Value) != 64 {
		return "", nil, false
	}
	now := s.now()
	s.mu.Lock()
	ss, ok := s.sessions[ck.Value]
	if ok && !now.Before(ss.expires) {
		delete(s.sessions, ck.Value)
		ok = false
	}
	s.mu.Unlock()
	if !ok {
		return "", nil, false
	}
	if !ss.caller.Owner {
		if s.D.Directory == nil {
			return "", nil, false
		}
		m, ok := s.D.Directory.Lookup(ss.caller.Username)
		if !ok || !m.Role.Can(model.PermDashboard) {
			s.drop(ck.Value)
			return "", nil, false
		}
		s.mu.Lock()
		ss.caller.Role, ss.caller.Member = m.Role, m
		s.mu.Unlock()
	}
	return ck.Value, ss, true
}

func (s *Server) drop(id string) {
	s.mu.Lock()
	delete(s.sessions, id)
	s.mu.Unlock()
}

// loopbackHost reports whether a Host or Origin host names this machine.
func loopbackHost(hostport string) bool {
	h := hostport
	if hh, _, err := net.SplitHostPort(hostport); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

const csp = "default-src 'none'; " +
	// Alpine evaluates its attribute expressions, which needs 'unsafe-eval'.
	// shortcut: CDN scripts, pinned by version; vendor them into web/ for offline servers.
	"script-src 'self' 'unsafe-eval' https://cdn.tailwindcss.com https://unpkg.com; " +
	"style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; " +
	"font-src https://fonts.gstatic.com; img-src 'self' data:; connect-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func secHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", csp)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// blocked methods can never be called from the browser.
var blocked = map[string]bool{"dash.open": true}

// Handler is the whole dashboard.
func (s *Server) Handler() http.Handler {
	static, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(static))
	mux := http.NewServeMux()

	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) {
		id, ss, ok := s.redeem(r.URL.Query().Get("t"))
		if !ok {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, expiredPage)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: id, Path: "/", HttpOnly: true,
			SameSite: http.SameSiteStrictMode, MaxAge: int(sessionLife / time.Second)})
		s.log(auditlog.Event{Type: auditlog.TypeLogin, Actor: ss.caller.Username, Detail: map[string]string{"method": "dashboard"}})
		http.Redirect(w, r, "/", http.StatusSeeOther) // drops the token from the address bar
	})
	mux.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		if id, ss, ok := s.current(r); ok && s.csrfOK(r, ss) {
			s.drop(id)
		}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		writeJSON(w, http.StatusOK, map[string]any{})
	})
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		_, ss, ok := s.current(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": rpc.Errorf(rpc.CodeForbidden, "signed out")})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"user": ss.caller.Username, "owner": ss.caller.Owner,
			"role": ss.caller.Role, "csrf": ss.csrf, "server": s.D.ServerName})
	})
	mux.HandleFunc("POST /api/rpc", func(w http.ResponseWriter, r *http.Request) {
		_, ss, ok := s.current(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, rpc.Response{Error: rpc.Errorf(rpc.CodeForbidden, "signed out; run asp dash again")})
			return
		}
		if !s.csrfOK(r, ss) {
			writeJSON(w, http.StatusForbidden, rpc.Response{Error: rpc.Errorf(rpc.CodeForbidden, "bad request origin")})
			return
		}
		var req rpc.Request
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil || json.Unmarshal(body, &req) != nil || req.Method == "" {
			writeJSON(w, http.StatusBadRequest, rpc.Response{Error: rpc.Errorf(rpc.CodeInvalid, "bad request")})
			return
		}
		if blocked[req.Method] {
			writeJSON(w, http.StatusForbidden, rpc.Response{Error: rpc.Errorf(rpc.CodeForbidden, "not allowed from the dashboard")})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		s.mu.Lock()
		c := ss.caller
		s.mu.Unlock()
		c.RemoteIP = "" // the browser is behind a tunnel; the address means nothing here
		writeJSON(w, http.StatusOK, s.D.RPC.Handle(ctx, c, req))
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			if _, _, ok := s.current(r); !ok {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusUnauthorized)
				io.WriteString(w, expiredPage)
				return
			}
		}
		files.ServeHTTP(w, r)
	})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secHeaders(w)
		if !loopbackHost(r.Host) {
			http.Error(w, "this dashboard only answers on localhost", http.StatusMisdirectedRequest)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

// csrfOK checks the CSRF header and, when the browser sends one, the Origin.
func (s *Server) csrfOK(r *http.Request, ss *session) bool {
	if o := r.Header.Get("Origin"); o != "" {
		o = strings.TrimPrefix(strings.TrimPrefix(o, "http://"), "https://")
		if !loopbackHost(o) || o != r.Host {
			return false
		}
	}
	got := r.Header.Get("X-Aspis-CSRF")
	return got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(ss.csrf)) == 1
}

const expiredPage = `<!doctype html><meta charset="utf-8"><title>Aspis</title>
<body style="font:15px/1.5 system-ui,sans-serif;background:#0c0b0a;color:#e7e5e4;display:grid;place-items:center;height:100vh;margin:0">
<div style="max-width:28rem;padding:2rem;border:1px solid #2a2724;border-radius:12px;background:#121110">
<h1 style="font-size:18px;margin:0 0 .5rem">This link has ended</h1>
<p style="color:#a8a29e;margin:0">Dashboard links work once and only for two minutes. Run <code style="color:#f0c27a">asp dash &lt;server&gt;</code> on your computer to open a new one.</p>
</div></body>`

// Serve listens on 127.0.0.1 only.
func (s *Server) Serve(ctx context.Context) error {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", fmt.Sprint(s.Port)))
	if err != nil {
		return err
	}
	return s.ServeListener(ctx, ln)
}

// ServeListener serves on ln. It refuses a listener that is not loopback.
func (s *Server) ServeListener(ctx context.Context, ln net.Listener) error {
	if a, ok := ln.Addr().(*net.TCPAddr); !ok || !a.IP.IsLoopback() {
		ln.Close()
		return errors.New("dash: refusing to listen on a non-loopback address")
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second,
		WriteTimeout: 45 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	go func() { <-ctx.Done(); _ = srv.Close() }()
	err := srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) || ctx.Err() != nil {
		return nil
	}
	return err
}

func init() {
	var srv *Server
	svc.Register(svc.Component{
		Name:  "dash",
		Order: 90,
		Init: func(d *svc.Deps) error {
			var cfg Config
			if err := store.Load(d.Path("dash.json"), &cfg); err != nil {
				return err
			}
			if cfg.Disabled {
				return nil
			}
			srv = New(d, cfg.port())
			srv.register()
			return nil
		},
		Run: func(ctx context.Context, d *svc.Deps) error {
			if srv == nil {
				return nil
			}
			return srv.Serve(ctx)
		},
	})
}
