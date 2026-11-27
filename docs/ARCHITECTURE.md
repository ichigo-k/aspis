# Aspis architecture

Spec: [requirements.md](requirements.md). Module path: `aspis`. Go 1.26.

## Shape

```
asp (laptop)                                   server
──────────────                                 ──────────────────────────────────────────
internal/cli  ──ssh (system OpenSSH)──▶ sshd ──▶ `aspd rpc` shim (runs as the user)
                                                   │ unix socket /run/aspd/aspd.sock
                                                   ▼
                                                 aspd serve (root, single process)
                                                   ├─ daemon: SO_PEERCRED uid → rpc.Caller (role)
                                                   ├─ rpc.Server: method → Perm check → handler
                                                   └─ components (svc.Register): sessions, share,
                                                      members, shield, alerts, dashboard, ...
```

* **sshd does all authentication.** aspd never sees passwords or private keys.
  The caller's identity is the uid the kernel reports for the socket peer.
* **Client transport** is the system `ssh`/`scp`/`ssh-keygen` binaries so
  `~/.ssh/config`, agents, FIDO2 keys and ProxyJump keep working. Interactive
  programs go through `cli.Env.Exec`; non-interactive calls through
  `rpc.Call(ctx, env.Runner(), host, method, params, &out)`.
* **Certificates** come only from `internal/ca` (x/crypto/ssh). sshd trusts
  `<state>/ca/user_ca.pub` via `TrustedUserCAKeys`.
* **All server state** lives under `svc.Deps.StateDir` (`/var/lib/aspd`) as
  0600 JSON files written with `internal/store` (atomic, locked). Only the
  aspd daemon process writes state.
* **Activity log** is `internal/auditlog` (JSON lines). It redacts
  secret-looking keys, but never pass secrets to it anyway.

## Shared contracts (stable; change only with a note in your report)

| Package | What |
|---|---|
| `internal/model` | Role/Permission table, Member, AllowEntry, BlockEntry, SessionInfo, Alert, `ParseDuration("7d")` |
| `internal/rpc` | wire protocol, `Server.Register(Method{Name, Perm, Handler})`, `Call` client, `Decode`, `Errorf` |
| `internal/svc` | `Deps` (StateDir, Log, RPC, CA, Secrets, hooks), `Register(Component)`, `RegisterSubcommand` |
| `internal/svc` hooks | `Directory` (members), `Shield`, `Sessions`, `AlertSink`, `Mailer` func — set in your component's `Init` |
| `internal/secrets` | `Store` interface + `Mask` |
| `internal/mailer` | `Mailer` interface, `Message`, `ErrNotConfigured` |
| `internal/ca` | `LoadOrCreate`, `Sign(pub, Spec)`, `Check` |
| `internal/store` | `Load`, `Save`, `Update[T]` |
| `internal/cli` | `Env`, `Command`, `Register(&Command{...})` replaces a stub by name, `ErrUsage`, `ExitError`, `newFlags`/`parse` helpers |
| `internal/daemon` | aspd process, socket, caller resolution |

## How a feature area plugs in (no shared-file edits)

Server side, in your package:

```go
func init() {
    svc.Register(svc.Component{Name: "shield", Order: 50,
        Init: func(d *svc.Deps) error { d.Shield = s; d.RPC.Register(rpc.Method{...}); return nil },
        Run:  func(ctx context.Context, d *svc.Deps) error { ...; <-ctx.Done(); return nil },
    })
}
```

then add **your own** file `cmd/aspd/<area>.go`: `package main; import _ "aspis/internal/<pkg>"`.

Init order: secrets/mailer/alerts `0`, members `10`, sessions `20`, everything else `50`.
Hooks may still be nil while your Init runs; read them lazily at call time.

Client side: add **your own** file `internal/cli/<area>.go` with
`func init() { Register(&Command{Name: "block", Run: runBlock}) }`. Usage,
Summary and Group are inherited from the stub in `commands.go` if left empty.

## RPC method naming

`<area>.<verb>`: `session.list`, `share.create`, `members.list`, `members.invite`,
`shield.block`, `alerts.test`, `settings.mail.set`, ... Every method declares a
`model.Permission`; there is no unauthenticated method. Owners pass every check.

## Ownership (parallel build)

| Area | Owns |
|---|---|
| sessions | `internal/session/**`, `internal/cli/sessions.go` (+tests), `cmd/aspd/session.go` |
| transfer | `internal/transfer/**`, `internal/cli/transfer.go`, `cmd/aspd/transfer.go` |
| share | `internal/share/**`, `internal/cli/share.go`, `cmd/aspd/share.go` |
| identity | `internal/members/**`, `internal/invite/**`, `internal/enroll/**`, `internal/sso/**`, `internal/cli/{members,invite,sso}.go`, `cmd/aspd/identity.go` |
| notify | `internal/secrets/**` (impl), `internal/mailer/**` (providers), `internal/alerts/**`, `internal/cli/alerts.go`, `cmd/aspd/notify.go` |
| shield | `internal/shield/**`, `internal/sshaudit/**`, `internal/cli/shield.go`, `cmd/aspd/shield.go` |
| dashboard | `internal/dashboard/**`, `internal/cli/dash.go`, `cmd/aspd/dashboard.go` |

## Conventions

* Linux-only code behind `//go:build linux`; everything must still `go vet`
  and `go test` on Windows/macOS (dev machines) via fakes.
* Never shell out with user-controlled strings; validate names
  (`sshconfig.ValidName`) and pass argv slices.
* System side effects (useradd, nft, sshd reload, tmux) go behind a small
  interface so tests use fakes.
* Tests required by the spec live next to the code they cover.
* Run before finishing: `gofmt -l .`, `go vet ./...`, `GOOS=linux go vet ./...`, `go test ./...`.
