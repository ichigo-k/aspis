package main

import (
	"context"
	"os"

	"aspis/internal/svc"
	"aspis/internal/transfer"
)

// `aspd xfer` is the server end of `asp push/pull/cp`. The client starts it
// with `ssh <server> aspd xfer`, so it runs as the logged-in user over the
// encrypted exec channel and needs no daemon, socket or extra permissions.
func init() {
	svc.RegisterSubcommand(svc.Subcommand{
		Name:    "xfer",
		Summary: "file transfer endpoint used by asp push/pull/cp (stdin/stdout)",
		Run: func(ctx context.Context, args []string) error {
			return transfer.Serve(os.Stdin, os.Stdout)
		},
	})
}
