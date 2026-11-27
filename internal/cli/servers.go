package cli

import (
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"aspis/internal/sshconfig"
)

func store(env *Env) sshconfig.Store { return sshconfig.Store{Dir: env.SSHDir} }

// reserved reports whether name is a command word. A server with such a name
// could never be reached with `asp <name>`.
func reserved(name string) bool {
	switch name {
	case "help", "version":
		return true
	}
	for _, c := range commands() {
		if c.Name == name {
			return true
		}
	}
	return false
}

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse lets flags appear before or after the positional arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, ErrUsage
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func runAdd(env *Env, args []string) error {
	fs := newFlags("add")
	port := fs.Int("port", 0, "ssh port")
	fs.IntVar(port, "p", 0, "ssh port")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 2 {
		return ErrUsage
	}
	name := pos[0]
	if reserved(name) {
		return fmt.Errorf("%q is an asp command, pick another name", name)
	}
	user, host, err := sshconfig.ParseTarget(pos[1])
	if err != nil {
		return err
	}
	srv := sshconfig.Server{Name: name, User: user, Host: host, Port: *port}
	if err := store(env).Add(srv); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "saved %s (%s). Connect with: asp %s\n", name, srv.Target(), name)
	return nil
}

func runLs(env *Env, args []string) error {
	if len(args) != 0 {
		return ErrUsage
	}
	all, err := store(env).List()
	if err != nil {
		return err
	}
	if len(all) == 0 {
		fmt.Fprintln(env.Stdout, "no servers yet. Add one with: asp add <name> <user@host>")
		return nil
	}
	tw := tabwriter.NewWriter(env.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tTARGET")
	for _, s := range all {
		fmt.Fprintf(tw, "%s\t%s\n", s.Name, s.Target())
	}
	return tw.Flush()
}

func runRm(env *Env, args []string) error {
	if len(args) != 1 {
		return ErrUsage
	}
	if err := store(env).Remove(args[0]); err != nil {
		return err
	}
	fmt.Fprintf(env.Stdout, "removed %s\n", args[0])
	return nil
}

func runConnect(env *Env, args []string) error {
	if len(args) != 1 {
		return ErrUsage
	}
	if _, err := store(env).Get(args[0]); err != nil {
		return fmt.Errorf("%w (see `asp ls`, add with `asp add`)", err)
	}
	return execOf(env)("ssh", []string{args[0]})
}

func execOf(env *Env) func(string, []string) error {
	if env.Exec == nil {
		return func(string, []string) error { return fmt.Errorf("cannot run programs here") }
	}
	return env.Exec
}
