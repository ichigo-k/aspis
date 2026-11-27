package cli

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"aspis/internal/rpc"
)

// Phase 2, owner side. All of these call aspd on the server (share.*).
//
//	asp share <server> <session> [--read-only] [--minutes N]
//	asp who <server> <session>
//	asp kick <server> <session> <guest>
//	asp unshare <server> <session>
func init() {
	const g = "2 Shared sessions"
	Register(&Command{Name: "share", Usage: "<server> <session> [--read-only] [--minutes N]", Summary: "make a one-time invite code", Group: g, Run: runShare})
	Register(&Command{Name: "who", Usage: "<server> <session>", Summary: "show who is in a session", Group: g, Run: runWho})
	Register(&Command{Name: "kick", Usage: "<server> <session> <guest>", Summary: "remove a guest at once", Group: g, Run: runKick})
	Register(&Command{Name: "unshare", Usage: "<server> <session>", Summary: "stop sharing and remove all guests", Group: g, Run: runUnshare})
}

type shareCreateParams struct {
	Session  string `json:"session"`
	ReadOnly bool   `json:"read_only"`
	Minutes  int    `json:"minutes,omitempty"`
}

func runShare(env *Env, args []string) error {
	readOnly, minutes := false, 0
	var pos []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--read-only":
			readOnly = true
		case "--minutes":
			i++
			if i >= len(args) {
				return ErrUsage
			}
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 || n > 24*60 {
				return fmt.Errorf("--minutes must be 1 to 1440")
			}
			minutes = n
		default:
			if strings.HasPrefix(a, "-") {
				return ErrUsage
			}
			pos = append(pos, a)
		}
	}
	server, sess, err := serverAndSession(env, pos)
	if err != nil {
		return err
	}
	var out struct {
		Code    string    `json:"code"`
		Port    int       `json:"port"`
		Expires time.Time `json:"expires"`
	}
	err = rpc.Call(env.Context(), env.Runner(), server, "share.create",
		shareCreateParams{Session: sess, ReadOnly: readOnly, Minutes: minutes}, &out)
	if err != nil {
		return err
	}
	mode := "can type"
	if readOnly {
		mode = "read-only"
	}
	fmt.Fprintf(env.Stdout, "Invite code: %s\n", out.Code)
	fmt.Fprintf(env.Stdout, "Guest %s. Works once. Expires %s.\n", mode, out.Expires.Local().Format(time.DateTime))
	if !strings.Contains(out.Code, ".") {
		fmt.Fprintln(env.Stderr, "warning: the enrollment endpoint is off on this server, so a guest cannot join with this code.")
	}
	extra := ""
	if out.Port != 0 && out.Port != 7443 {
		extra = fmt.Sprintf(" --enroll-port %d", out.Port)
	}
	fmt.Fprintf(env.Stdout, "Guest runs: asp join <server-address> %s --code %s%s\n", sess, out.Code, extra)
	return nil
}

type shareSessParams struct {
	Session string `json:"session"`
	Guest   string `json:"guest,omitempty"`
}

func runWho(env *Env, args []string) error {
	server, sess, err := serverAndSession(env, args)
	if err != nil {
		return err
	}
	var out struct {
		Guests []string `json:"guests"`
	}
	if err := rpc.Call(env.Context(), env.Runner(), server, "share.who", shareSessParams{Session: sess}, &out); err != nil {
		return err
	}
	if len(out.Guests) == 0 {
		fmt.Fprintln(env.Stdout, "no guests")
		return nil
	}
	for _, g := range out.Guests {
		fmt.Fprintln(env.Stdout, g)
	}
	return nil
}

func runKick(env *Env, args []string) error {
	if len(args) != 3 {
		return ErrUsage
	}
	server, sess, err := serverAndSession(env, args[:2])
	if err != nil {
		return err
	}
	if err := rpc.Call(env.Context(), env.Runner(), server, "share.kick", shareSessParams{Session: sess, Guest: args[2]}, nil); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "removed %s from %s\n", args[2], sess)
	return nil
}

func runUnshare(env *Env, args []string) error {
	server, sess, err := serverAndSession(env, args)
	if err != nil {
		return err
	}
	var out struct {
		Kicked int `json:"kicked"`
	}
	if err := rpc.Call(env.Context(), env.Runner(), server, "share.unshare", shareSessParams{Session: sess}, &out); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "stopped sharing %s; removed %d guest(s)\n", sess, out.Kicked)
	return nil
}
