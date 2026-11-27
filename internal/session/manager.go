package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/user"
	"sync"

	"aspis/internal/auditlog"
	"aspis/internal/model"
	"aspis/internal/svc"
)

func init() {
	svc.Register(svc.Component{
		Name:  "sessions",
		Order: 20,
		Init: func(d *svc.Deps) error {
			d.Sessions = &Manager{Log: d.Log}
			return nil
		},
	})
}

// Manager is aspd's view of every user's sessions. It implements svc.Sessions
// by dialing the per-user host sockets; it never starts or owns a shell.
type Manager struct {
	Log *auditlog.Logger

	// Overridable for tests.
	LookupUser func(owner string) (*user.User, error)
	dial       func(u *user.User, name string) (net.Conn, error)
	list       func(u *user.User) ([]Info, error)
}

var _ svc.Sessions = (*Manager)(nil)

func (m *Manager) lookup(owner string) (*user.User, error) {
	if m.LookupUser != nil {
		return m.LookupUser(owner)
	}
	return user.Lookup(owner)
}

func (m *Manager) dialFn() func(*user.User, string) (net.Conn, error) {
	if m.dial != nil {
		return m.dial
	}
	return Dial
}

func (m *Manager) listFn() func(*user.User) ([]Info, error) {
	if m.list != nil {
		return m.list
	}
	return List
}

func toModel(in Info) model.SessionInfo {
	return model.SessionInfo{Name: in.Name, Owner: in.Owner, Created: in.Created, Attached: in.Attached}
}

// List implements svc.Sessions. An empty owner lists every user's sessions.
func (m *Manager) List(owner string) ([]model.SessionInfo, error) {
	var users []*user.User
	if owner != "" {
		u, err := m.lookup(owner)
		if err != nil {
			return nil, err
		}
		users = []*user.User{u}
	} else {
		all, err := allUsers()
		if err != nil {
			return nil, err
		}
		users = all
	}
	var out []model.SessionInfo
	for _, u := range users {
		infos, err := m.listFn()(u)
		if err != nil {
			continue
		}
		for _, in := range infos {
			out = append(out, toModel(in))
		}
	}
	return out, nil
}

// Exists implements svc.Sessions.
func (m *Manager) Exists(owner, session string) bool {
	_, err := m.request(owner, session, Hello{Mode: ModeInfo})
	return err == nil
}

func (m *Manager) request(owner, session string, h Hello) (Info, error) {
	u, err := m.lookup(owner)
	if err != nil {
		return Info{}, err
	}
	c, err := m.dialFn()(u, session)
	if err != nil {
		return Info{}, err
	}
	return Request(c, h)
}

// Guests implements svc.Sessions.
func (m *Manager) Guests(owner, session string) []string {
	in, err := m.request(owner, session, Hello{Mode: ModeInfo})
	if err != nil {
		return nil
	}
	return in.Guests
}

// KickGuest implements svc.Sessions.
func (m *Manager) KickGuest(owner, session, guest string) error {
	_, err := m.request(owner, session, Hello{Mode: ModeKick, Target: guest})
	return err
}

// SetGuestsOpen implements svc.Sessions.
func (m *Manager) SetGuestsOpen(owner, session string, open bool) error {
	mode := ModeClose
	if open {
		mode = ModeOpen
	}
	_, err := m.request(owner, session, Hello{Mode: mode})
	return err
}

// AttachGuest implements svc.Sessions: it joins the owner's live session as a
// guest and relays rw (the guest's terminal) until the guest leaves, is kicked,
// or the session ends. Commands the guest submits are written to the activity log.
func (m *Manager) AttachGuest(ctx context.Context, g svc.GuestAttach, rw io.ReadWriter) error {
	u, err := m.lookup(g.Owner)
	if err != nil {
		return err
	}
	conn, err := m.dialFn()(u, g.Session)
	if err != nil {
		return err
	}
	defer conn.Close()
	hello := Hello{Mode: ModeAttach, Guest: true, Name: g.Guest, ReadOnly: g.ReadOnly,
		Cols: uint16(g.Cols), Rows: uint16(g.Rows)}
	if err := writeFrame(conn, jsonFrame(fHello, hello)); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() { <-ctx.Done(); conn.Close() }()

	// guest -> host. The reader may stay blocked in rw.Read after we return.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		buf := make([]byte, 4096)
		for {
			n, err := rw.Read(buf)
			if n > 0 {
				if writeFrame(conn, frame{fData, append([]byte(nil), buf[:n]...)}) != nil {
					return
				}
			}
			if err != nil {
				conn.Close() // the guest hung up
				return
			}
		}
	}()

	// host -> guest
	for {
		f, err := readFrame(conn)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return nil // a dropped socket means the session or the guest is gone
		}
		switch f.typ {
		case fData:
			if _, err := rw.Write(f.data); err != nil {
				return nil
			}
		case fCommand:
			if m.Log != nil {
				_ = m.Log.Log(auditlog.Event{Type: auditlog.TypeCommand, Actor: g.Guest, Session: g.Session,
					Detail: map[string]string{"owner": g.Owner, "line": string(f.data)}})
			}
		case fKicked, fExit:
			return nil
		case fError:
			return fmt.Errorf("session: %s", f.data)
		}
	}
}
