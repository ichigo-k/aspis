// Package cli implements the `asp` command line.
//
// commands.go lists every command from docs/requirements.md; unbuilt ones run
// `stub`. A feature area replaces its stubs from its own file with
// Register(&Command{...}) in an init(), so areas never edit a shared file.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"aspis/internal/sshx"
	"aspis/internal/update"
)

// Env is what a command runs with. Tests build their own with fakes.
type Env struct {
	Ctx       context.Context
	Stdin     io.Reader
	Stdout    io.Writer
	Stderr    io.Writer
	SSHDir    string // ~/.ssh
	ConfigDir string // client state, <UserConfigDir>/aspis
	// Exec hands the terminal to a system program (ssh, scp, ssh-keygen).
	// It returns *ExitError when the program exits non-zero.
	Exec func(prog string, args []string) error
	// Sleep waits between reconnect attempts (time.Sleep when nil).
	Sleep func(time.Duration)
	// SSH runs non-interactive remote commands (aspd rpc). sshx.Default when nil.
	SSH sshx.Runner
	// Update looks up new releases; nil turns every update feature off.
	Update *update.Checker
	// UpdateNotice allows the one-line notice after a command (terminals only).
	UpdateNotice bool
}

// Context returns env.Ctx or Background.
func (e *Env) Context() context.Context {
	if e.Ctx != nil {
		return e.Ctx
	}
	return context.Background()
}

// Runner returns env.SSH or sshx.Default.
func (e *Env) Runner() sshx.Runner {
	if e.SSH != nil {
		return e.SSH
	}
	return sshx.Default
}

// Command is one `asp <name> ...` subcommand.
type Command struct {
	Name    string
	Usage   string // arguments only, e.g. "<name> <user@host>"
	Summary string
	Group   string // help section; leading digit orders sections
	Run     func(env *Env, args []string) error
}

var (
	// ErrUsage makes asp print the command's usage and exit 2.
	ErrUsage = errors.New("wrong arguments")
	// ErrNotImplemented is returned by commands not built yet.
	ErrNotImplemented = errors.New("not implemented yet")
)

// ExitError carries a child program's exit code through to asp's own exit,
// without printing anything (the program already spoke for itself).
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

var registered = map[string]*Command{}

// Register adds a command or replaces the stub with the same name.
// Registering the same name twice panics.
func Register(c *Command) {
	if _, dup := registered[c.Name]; dup {
		panic("cli: duplicate Register of " + c.Name)
	}
	registered[c.Name] = c
}

// App dispatches commands.
type App struct{ cmds map[string]*Command }

// New builds the command table: commands() overlaid with Register'd ones.
func New() *App {
	a := &App{cmds: map[string]*Command{}}
	for _, c := range commands() {
		a.cmds[c.Name] = c
	}
	for n, c := range registered {
		if base, ok := a.cmds[n]; ok {
			merged := *c
			if merged.Usage == "" {
				merged.Usage = base.Usage
			}
			if merged.Summary == "" {
				merged.Summary = base.Summary
			}
			if merged.Group == "" {
				merged.Group = base.Group
			}
			c = &merged
		}
		a.cmds[n] = c
	}
	return a
}

// Commands returns all commands sorted by group then name.
func (a *App) Commands() []*Command {
	out := make([]*Command, 0, len(a.cmds))
	for _, c := range a.cmds {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Run executes args (without the program name) and returns the exit code.
// `asp <server>` is shorthand for `asp connect <server>`.
func (a *App) Run(env *Env, args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.help(env.Stdout)
		return 0
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Fprintln(env.Stdout, "asp", Version)
		return 0
	}
	if args[0] != "update" {
		defer startUpdateCheck(env)()
	}
	c, ok := a.cmds[args[0]]
	rest := args[1:]
	if !ok {
		if strings.HasPrefix(args[0], "-") {
			fmt.Fprintf(env.Stderr, "asp: unknown option %s (try asp help)\n", args[0])
			return 2
		}
		c, rest = a.cmds["connect"], args
	}
	err := c.Run(env, rest)
	var xe *ExitError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &xe):
		return xe.Code
	case errors.Is(err, ErrUsage):
		fmt.Fprintf(env.Stderr, "usage: asp %s %s\n", c.Name, c.Usage)
		return 2
	default:
		fmt.Fprintf(env.Stderr, "asp: %v\n", err)
		return 1
	}
}

// Version is set at build time with -ldflags "-X aspis/internal/cli.Version=...".
var Version = "dev"

func (a *App) help(w io.Writer) {
	fmt.Fprintln(w, "asp: SSH with sessions that survive, sharing, and a shield.")
	fmt.Fprintln(w, "\nusage: asp <server>            connect to a saved server")
	fmt.Fprintln(w, "       asp <command> [args]")
	group := ""
	for _, c := range a.Commands() {
		if c.Group != group {
			group = c.Group
			fmt.Fprintf(w, "\n%s:\n", strings.TrimLeft(group, "0123456789 "))
		}
		fmt.Fprintf(w, "  %-46s %s\n", strings.TrimSpace(c.Name+" "+c.Usage), c.Summary)
	}
}
