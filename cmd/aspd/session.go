package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"text/tabwriter"
	"time"

	"aspis/internal/session"
	"aspis/internal/svc"
)

// `aspd session ...` is the native session keeper. Every verb runs as the
// logged-in user over SSH, so a user can only ever reach their own sessions.
//
//	aspd session new <name>      start a session and attach to it
//	aspd session attach <name>   attach to a running session
//	aspd session ls              list your sessions
//	aspd session kill <name>     end a session
//	aspd session host <name>     (internal) the process that owns the shell
//
// Ending an attach always exits 0 so that asp can treat ssh's own failure code
// (255) as "connection lost, reconnect".
func init() {
	svc.RegisterSubcommand(svc.Subcommand{
		Name:    "session",
		Summary: "persistent sessions: new|attach|ls|kill",
		Run:     runSession,
	})
}

func init() {
	svc.RegisterSubcommand(svc.Subcommand{
		Name:    "detach",
		Summary: "leave the session you are in; it keeps running",
		Run:     runDetach,
	})
}

// runDetach is typed inside a session. It asks that session's host to drop
// the owner's connections; the shell keeps running.
func runDetach(_ context.Context, args []string) error {
	if len(args) != 0 {
		return errors.New("usage: aspd detach")
	}
	name := os.Getenv(session.EnvSession)
	if name == "" {
		return errors.New("you are not inside an aspd session (start one with: asp new <server> <name>)")
	}
	c, err := dialOwn(name)
	if err != nil {
		return fmt.Errorf("cannot reach session %q: %w", name, err)
	}
	_, err = session.Request(c, session.Hello{Mode: session.ModeDetach})
	return err
}

func runSession(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: aspd session new|attach|ls|kill <name>")
	}
	verb, rest := args[0], args[1:]
	switch verb {
	case "host":
		return sessionHost(ctx, rest)
	case "new":
		name, err := oneName(rest)
		if err != nil {
			return err
		}
		if err := session.ValidName(name); err != nil {
			return err
		}
		if c, err := dialOwn(name); err == nil {
			c.Close()
			return fmt.Errorf("session %q already exists (attach with: asp attach <server> %s)", name, name)
		}
		cols, rows := session.TerminalSize(os.Stdout)
		if err := session.SpawnHost(name, cols, rows); err != nil {
			return err
		}
		return sessionAttach(ctx, name)
	case "attach":
		name, err := oneName(rest)
		if err != nil {
			return err
		}
		return sessionAttach(ctx, name)
	case "ls":
		return sessionList(os.Stdout)
	case "kill":
		name, err := oneName(rest)
		if err != nil {
			return err
		}
		c, err := dialOwn(name)
		if err != nil {
			return err
		}
		if _, err := session.Request(c, session.Hello{Mode: session.ModeKill}); err != nil {
			return err
		}
		fmt.Printf("killed %s\n", name)
		return nil
	}
	return fmt.Errorf("unknown session command %q", verb)
}

func oneName(args []string) (string, error) {
	if len(args) != 1 {
		return "", errors.New("usage: aspd session <verb> <name>")
	}
	return args[0], nil
}

func sessionHost(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("session host", flag.ContinueOnError)
	cols := fs.Uint("cols", 80, "")
	rows := fs.Uint("rows", 24, "")
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 {
		return errors.New("usage: aspd session host [--cols N] [--rows N] <name>")
	}
	name := fs.Arg(0)
	ln, err := session.Listen(name)
	if err != nil {
		return err
	}
	// The shell inherits this, so `aspd detach` typed inside finds its session.
	if err := os.Setenv(session.EnvSession, name); err != nil {
		ln.Close()
		return err
	}
	term, err := session.StartPTY(uint16(*cols), uint16(*rows))
	if err != nil {
		ln.Close()
		return err
	}
	owner := "unknown"
	if u, err := user.Current(); err == nil {
		owner = u.Username
	}
	h := session.NewHost(name, owner, term)
	_, err = h.Run(ctx, ln) // closes ln, which removes the socket file
	return err
}

func sessionAttach(ctx context.Context, name string) error {
	conn, err := dialOwn(name)
	if err != nil {
		if session.IsNoSession(err) {
			return fmt.Errorf("no session named %q (see: asp sessions <server>)", name)
		}
		return err
	}
	restore, err := session.RawMode(os.Stdin)
	if err != nil {
		conn.Close()
		return err
	}
	cols, rows := session.TerminalSize(os.Stdout)
	fmt.Fprintf(os.Stderr, "[session %s: type `aspd detach` or press Ctrl-b d to leave it running; `exit` ends it]\r\n", name)
	ctx, cancel := context.WithCancel(ctx)
	out, code, err := session.Attach(ctx, conn, os.Stdin, os.Stdout, session.AttachOptions{
		Hello:  session.Hello{Cols: cols, Rows: rows},
		Detach: true,
		Resize: session.WatchResize(ctx, os.Stdout),
	})
	cancel()
	restore()
	if err != nil {
		return err
	}
	switch out {
	case session.Detached:
		fmt.Fprintf(os.Stderr, "\r\n[detached from %s]\r\n", name)
	case session.Exited:
		fmt.Fprintf(os.Stderr, "\r\n[session %s ended (exit %d)]\r\n", name, code)
	case session.Kicked:
		fmt.Fprintf(os.Stderr, "\r\n[you were removed from %s]\r\n", name)
	case session.Lost:
		fmt.Fprintf(os.Stderr, "\r\n[connection to %s closed; the session keeps running]\r\n", name)
	}
	return nil
}

func sessionList(w io.Writer) error {
	infos, err := listOwn()
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	for _, in := range infos {
		fmt.Fprintf(tw, "%s\tcreated %s\tattached %d\n", in.Name, in.Created.Local().Format(time.DateTime), in.Attached)
	}
	return tw.Flush()
}

// dialOwn connects to one of the current user's own sessions.
func dialOwn(name string) (net.Conn, error) {
	me, err := session.Self()
	if err != nil {
		return nil, err
	}
	return session.Dial(me, name)
}

func listOwn() ([]session.Info, error) {
	me, err := session.Self()
	if err != nil {
		return nil, err
	}
	return session.List(me)
}
