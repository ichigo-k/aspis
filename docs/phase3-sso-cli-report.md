# Phase 3 sign-in: client commands report

## What was built

Files: `internal/cli/sso.go`, `internal/cli/sso_test.go`. The three stubs (`configure`, `login`, `allow`) were removed from `internal/cli/commands.go`; the commands register themselves in `sso.go` `init()`.

| Command | What it does |
|---|---|
| `asp configure <server>` | `sso.status`, prints `github: configured` / `not configured` |
| `asp configure <server> github\|google [--client-id X] [--secret-stdin]` | Asks for the client id (visible). Reads the secret hidden on a terminal (`golang.org/x/term`), or one line from stdin when stdin is not a terminal or `--secret-stdin` is given. Calls `sso.configure`. Prints a one-line setup hint. Any other `--flag` (for example `--secret=...`) is a usage error, so a secret can never be an argument. The secret is never printed. |
| `asp allow <server> <rule> [--role user\|admin]` | `allow.add`. Default role `user`. |
| `asp allow <server> --list` / `--remove <rule>` | `allow.list` (table) / `allow.remove` |
| `asp login <host> [--provider github\|google] [--pin PIN] [--enroll-port N] [-p N]` | See below. |

Rules checked on the client: `github:<user>`, `github-org:<org>[/<team>]`, `google:@<domain>`. The server stays the authority.

### login flow
1. Pin: `--pin` (16 base32 characters, dashes allowed), or the pin saved in `<ConfigDir>/known_enroll.json` (`host:port` -> pin, mode 0600, atomic write). No pin and none saved: clear error.
2. `login.start` over pinned TLS (`enroll.Post`). Only after it succeeds is the pin saved (first time).
3. Prints `Open <verification_uri> and enter code <user_code>` (control characters removed).
4. Fresh ed25519 key in a 0700 temp dir (`writeGuestKey`). Polls `login.poll` every `max(interval, 2s)`. Stops at `expires_in` (default 600s, cap 1800s), on a server error, or when `env.Context()` ends (Ctrl-C).
5. On ok: writes the cert, validates the user name, and runs `ssh` via `env.Exec`: `-p`, `-i`, `CertificateFile`, `IdentitiesOnly=yes`, `IdentityAgent=none`, no password, strict host key file when `host_key` is sent, keepalive, `user@host`. No `-t` and no forced command.
6. Saves the host for `asp ls` under a free name (server name or host) unless host+user+port is already saved. The temp dir is removed on every exit.

Pin safety: a `--pin` that differs from the saved one is refused with a `WARNING`. A saved pin that no longer matches the server gives a `WARNING` like ssh's changed-host-key message. The file is never updated silently.

## Tests (`internal/cli/sso_test.go`)
`TestConfigureSecretFromStdinNeverShown`, `TestConfigurePromptsForIDThenReadsSecretLine`, `TestConfigureRefusesSecretInArguments`, `TestConfigureEmptySecretRefused`, `TestConfigureStatus`, `TestAllowAddListRemove`, `TestAllowValidatesRulesAndUsage`, `TestAllowServerErrorShown`, `TestLoginHappyPath` (pending, pending, ok; cert and known_hosts checked; no ForceCommand; temp dir gone; saved once), `TestLoginRemembersPinAndRefusesChange`, `TestLoginRememberedPinMismatchWarns`, `TestLoginDeniedStopsCleanly`, `TestLoginTimesOut`, `TestLoginCancelled`, `TestLoginUsage`.
The login tests use a real `enroll.Server` with fake `login.start` / `login.poll` handlers. The configure and allow tests use the fake rpc runner.

## Command output
- `go test -count=1 ./internal/cli`: `ok aspis/internal/cli 5.454s`
- Full `go test -count=1 ./...`: every package ok except `aspis/internal/sso`, which failed to build (`internal\sso\login.go:272:6: undefined: asRPC`). That is the other worker's package, still being edited. `go vet ./internal/cli` is clean.
- `go vet ./...`: only the same `internal/sso` error.
- `gofmt -l internal cmd`: only `internal\sso\sso.go` (other worker's file). Nothing in `internal/cli`.
- `GOOS=linux`, `darwin`, `windows` `go build ./cmd/asp`: all exit 0.

## Limits and risks
- **Rate limit.** The enrollment endpoint allows 12 requests per address per minute (`rateMax` in `internal/enroll/enroll.go`). Polling every 2s is 30 per minute. The client waits 20s after a "too many requests" error and keeps going, but the server worker should either exempt `login.poll` or send a larger `interval` (5s keeps it under the limit).
- `--code` from the task text was not built: the contract has no code parameter, `--pin` is used instead.
- Provider defaults to `github` when `--provider` is not given.
- Timeout is counted from the wait times, not a wall clock, so a slow network lets the real wait run a little longer.
- Real ssh with a certificate, and the hidden terminal prompt, were not run (no terminal or sshd here). Only fakes were tested.
- A login that works does not save the pin if `ConfigDir` is empty (tests only).
