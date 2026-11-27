// Package daemon is the aspd process: it owns all server state, serves the
// control socket, and runs every registered component.
//
// Trust model: sshd authenticates users. A user's `aspd rpc` shim (running as
// that user) connects to the daemon's unix socket; the daemon learns the uid
// from the kernel (SO_PEERCRED) and maps it to a role. Nothing the client
// sends can change who it is.
package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"aspis/internal/auditlog"
	"aspis/internal/ca"
	"aspis/internal/model"
	"aspis/internal/rpc"
	"aspis/internal/store"
	"aspis/internal/svc"
)

// Version is set at build time.
var Version = "dev"

// Config is aspd's own configuration (state/config.json, env overrides).
type Config struct {
	StateDir   string   `json:"-"`
	Socket     string   `json:"socket"`
	ServerName string   `json:"server_name"`
	Owners     []string `json:"owners"` // unix users with full rights (root always is one)
}

// DefaultStateDir is where aspd keeps state unless ASPD_STATE is set.
const DefaultStateDir = "/var/lib/aspd"

// DefaultSocket is the control socket unless configured.
const DefaultSocket = "/run/aspd/aspd.sock"

// userDefaults picks the folders when nothing is configured. Root (or a
// system with no uid) uses the system folders. Anyone else gets folders in
// their own home, so `aspd serve` works without exports or sudo. A normal
// user still talks to a root daemon when its socket exists.
func userDefaults(euid int, home string, rootSocketExists bool) (state, socket string) {
	if euid <= 0 || home == "" {
		return DefaultStateDir, DefaultSocket
	}
	state = filepath.Join(home, ".local", "state", "aspd")
	if rootSocketExists {
		return state, DefaultSocket
	}
	return state, filepath.Join(state, "aspd.sock")
}

// LoadConfig reads env ASPD_STATE / ASPD_SOCKET and <state>/config.json.
func LoadConfig() (Config, error) {
	home, _ := os.UserHomeDir()
	_, statErr := os.Stat(DefaultSocket)
	defState, defSocket := userDefaults(os.Geteuid(), home, statErr == nil)
	c := Config{StateDir: os.Getenv("ASPD_STATE")}
	if c.StateDir == "" {
		c.StateDir = defState
	}
	// A normal user running `aspd rpc` cannot read root's config, and needs
	// only the socket path, so an unreadable file means "use the defaults".
	if err := store.Load(filepath.Join(c.StateDir, "config.json"), &c); err != nil && !errors.Is(err, fs.ErrPermission) {
		return c, err
	}
	if s := os.Getenv("ASPD_SOCKET"); s != "" {
		c.Socket = s
	}
	if c.Socket == "" {
		c.Socket = defSocket
	}
	if c.ServerName == "" {
		c.ServerName, _ = os.Hostname()
	}
	return c, nil
}

// Daemon is a running aspd.
type Daemon struct {
	Cfg  Config
	Deps *svc.Deps
	// PeerUID returns the uid of the process on the other end of conn.
	// Defaults to the kernel's peer credentials; tests override it.
	PeerUID func(conn net.Conn) (int, error)
	// LookupUser maps uid to a unix user name (os/user by default).
	LookupUser func(uid int) (string, error)
}

// New builds the daemon and Inits all registered components.
func New(cfg Config) (*Daemon, error) {
	if err := os.MkdirAll(cfg.StateDir, 0o700); err != nil {
		return nil, err
	}
	log, err := auditlog.Open(filepath.Join(cfg.StateDir, "activity.log"))
	if err != nil {
		return nil, err
	}
	d := &Daemon{Cfg: cfg, PeerUID: peerUID, LookupUser: lookupUser}
	authority, err := ca.LoadOrCreate(filepath.Join(cfg.StateDir, "ca"))
	if err != nil {
		log.Close()
		return nil, err
	}
	d.Deps = &svc.Deps{StateDir: cfg.StateDir, ServerName: cfg.ServerName, Log: log, RPC: rpc.NewServer(), Now: time.Now, CA: authority, Owners: cfg.Owners}
	d.registerBuiltins()
	for _, c := range svc.Components() {
		if c.Init == nil {
			continue
		}
		if err := c.Init(d.Deps); err != nil {
			return nil, fmt.Errorf("init %s: %w", c.Name, err)
		}
	}
	return d, nil
}

// Close releases the activity log.
func (d *Daemon) Close() error { return d.Deps.Log.Close() }

func (d *Daemon) registerBuiltins() {
	d.Deps.RPC.Register(rpc.Method{Name: "aspd.whoami", Perm: model.PermShell,
		Handler: func(_ context.Context, c rpc.Caller, _ json.RawMessage) (any, error) {
			return map[string]any{"caller": c, "server": d.Cfg.ServerName, "version": Version}, nil
		}})
	d.Deps.RPC.Register(rpc.Method{Name: "aspd.methods", Perm: model.PermShell,
		Handler: func(context.Context, rpc.Caller, json.RawMessage) (any, error) { return d.Deps.RPC.Methods(), nil }})
}

// Serve listens on the control socket and runs components until ctx ends.
func (d *Daemon) Serve(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(d.Cfg.Socket), 0o755); err != nil {
		return err
	}
	_ = os.Remove(d.Cfg.Socket)
	ln, err := net.Listen("unix", d.Cfg.Socket)
	if err != nil {
		return err
	}
	// Anyone may connect; identity comes from peer credentials, not the mode.
	_ = os.Chmod(d.Cfg.Socket, 0o666)
	return d.ServeListener(ctx, ln)
}

// ServeListener serves rpc connections on ln and runs components.
func (d *Daemon) ServeListener(ctx context.Context, ln net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	errc := make(chan error, 1)
	for _, c := range svc.Components() {
		if c.Run == nil {
			continue
		}
		wg.Add(1)
		go func(c svc.Component) {
			defer wg.Done()
			if err := c.Run(ctx, d.Deps); err != nil && ctx.Err() == nil {
				fmt.Fprintf(os.Stderr, "aspd: component %s: %v\n", c.Name, err)
			}
		}(c)
	}
	go func() { <-ctx.Done(); ln.Close() }()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				wg.Wait()
				return nil
			}
			select {
			case errc <- err:
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				wg.Wait()
				return err
			}
			continue
		}
		go d.handle(ctx, conn)
	}
}

// handshake is the first line the shim sends: "ASPD/1 <remote-ip>".
const handshakePrefix = "ASPD/1"

func (d *Daemon) handle(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	uid, err := d.PeerUID(conn)
	if err != nil {
		fmt.Fprintf(conn, `{"error":{"code":"forbidden","message":"cannot identify caller"}}`+"\n")
		return
	}
	br := bufio.NewReader(conn)
	line, err := br.ReadString('\n')
	if err != nil || !strings.HasPrefix(line, handshakePrefix) {
		return
	}
	remoteIP := strings.TrimSpace(strings.TrimPrefix(line, handshakePrefix))
	if net.ParseIP(remoteIP) == nil {
		remoteIP = "" // advisory only: the user's own process supplied it
	}
	c := d.Resolve(uid)
	c.RemoteIP = remoteIP
	_ = d.Deps.RPC.ServeConn(ctx, br, conn, c)
}

// Resolve maps a uid to a Caller. Unknown users get no role (default deny).
func (d *Daemon) Resolve(uid int) rpc.Caller {
	c := rpc.Caller{UID: uid}
	name, err := d.LookupUser(uid)
	if err != nil {
		return c
	}
	c.Username = name
	if uid == 0 {
		c.Owner, c.Role = true, model.RoleAdmin
		return c
	}
	for _, o := range d.Cfg.Owners {
		if o == name {
			c.Owner, c.Role = true, model.RoleAdmin
			return c
		}
	}
	if d.Deps.Directory != nil {
		if m, ok := d.Deps.Directory.Lookup(name); ok {
			c.Member, c.Role = m, m.Role
		}
	}
	return c
}

func lookupUser(uid int) (string, error) {
	u, err := user.LookupId(strconv.Itoa(uid))
	if err != nil {
		return "", err
	}
	return u.Username, nil
}

// RunShim is `aspd rpc`: it relays stdin/stdout to the daemon socket.
func RunShim(socket string, stdin io.Reader, stdout io.Writer) error {
	conn, err := net.Dial("unix", socket)
	if err != nil {
		return fmt.Errorf("aspd is not running (cannot reach %s): %w", socket, err)
	}
	defer conn.Close()
	ip := ""
	if f := strings.Fields(os.Getenv("SSH_CONNECTION")); len(f) > 0 {
		ip = f[0]
	}
	if _, err := fmt.Fprintf(conn, "%s %s\n", handshakePrefix, ip); err != nil {
		return err
	}
	go func() {
		_, _ = io.Copy(conn, stdin)
		if uc, ok := conn.(*net.UnixConn); ok {
			_ = uc.CloseWrite()
		}
	}()
	_, err = io.Copy(stdout, conn)
	return err
}
