package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"aspis/internal/session"
	"aspis/internal/svc"
)

// `aspd guest <owner> <session> <name> [ro]` is the forced command in a share
// certificate. It joins ONE session as a guest and does nothing else, so a
// guest never gets a shell. Ending it always exits 0, like `aspd session`.
func init() {
	svc.RegisterSubcommand(svc.Subcommand{
		Name:    "guest",
		Summary: "(internal) join one shared session as a guest",
		Run:     runGuest,
	})
}

func runGuest(ctx context.Context, args []string) error {
	if len(args) < 3 || len(args) > 4 || (len(args) == 4 && args[3] != "ro") {
		return errors.New("usage: aspd guest <owner> <session> <name> [ro]")
	}
	owner, name, guest := args[0], args[1], args[2]
	readOnly := len(args) == 4
	if err := session.ValidName(name); err != nil {
		return err
	}
	me, err := session.Self()
	if err != nil {
		return err
	}
	// The cert only logs in as the owner, so a mismatch means a bad cert.
	if me.Username != owner {
		return errors.New("this invite is not for this account")
	}
	conn, err := session.Dial(me, name)
	if err != nil {
		if session.IsNoSession(err) {
			return fmt.Errorf("the session %q has ended", name)
		}
		return err
	}
	restore, err := session.RawMode(os.Stdin)
	if err != nil {
		conn.Close()
		return err
	}
	cols, rows := session.TerminalSize(os.Stdout)
	ctx, cancel := context.WithCancel(ctx)
	out, _, err := session.Attach(ctx, conn, os.Stdin, os.Stdout, session.AttachOptions{
		Hello:  session.Hello{Guest: true, Name: guest, ReadOnly: readOnly, Cols: cols, Rows: rows},
		Detach: true,
		Resize: session.WatchResize(ctx, os.Stdout),
	})
	cancel()
	restore()
	if err != nil {
		return err
	}
	switch out {
	case session.Kicked:
		fmt.Fprintf(os.Stderr, "\r\n[you were removed from the session]\r\n")
	case session.Exited:
		fmt.Fprintf(os.Stderr, "\r\n[the session ended]\r\n")
	case session.Detached:
		fmt.Fprintf(os.Stderr, "\r\n[you left the session]\r\n")
	}
	return nil
}
