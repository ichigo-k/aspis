// Command aspd is the Aspis server-side helper.
//
// Feature areas plug in by adding a file to this directory that blank-imports
// their package (e.g. `import _ "aspis/internal/shield"`); the package
// registers itself with svc.Register / svc.RegisterSubcommand in init().
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"aspis/internal/daemon"
	"aspis/internal/svc"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "aspd:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) == 0 {
		usage()
		return nil
	}
	switch args[0] {
	case "serve":
		cfg, err := daemon.LoadConfig()
		if err != nil {
			return err
		}
		d, err := daemon.New(cfg)
		if err != nil {
			return err
		}
		return d.Serve(ctx)
	case "rpc":
		cfg, err := daemon.LoadConfig()
		if err != nil {
			return err
		}
		return daemon.RunShim(cfg.Socket, os.Stdin, os.Stdout)
	case "version":
		fmt.Println("aspd", daemon.Version)
		versionNotice(ctx)
		return nil
	case "help", "-h", "--help":
		usage()
		return nil
	}
	if s, ok := svc.LookupSubcommand(args[0]); ok {
		return s.Run(ctx, args[1:])
	}
	return fmt.Errorf("unknown command %q", args[0])
}

func usage() {
	fmt.Println("usage: aspd serve | rpc | version")
	for _, s := range svc.Subcommands() {
		fmt.Printf("       aspd %-10s %s\n", s.Name, s.Summary)
	}
}
