# Phase 3 security fixes: medium, low and "not wired"

Fixes for the medium (M1 to M10), low (L1 to L14) and wiring findings in `docs/phase3-security-review.md`. The high findings are in `docs/phase3-security-fixes.md` (another change). Nothing is committed.

## Medium

| Item | Fix | Where |
|---|---|---|
| M1 revoke not durable | Revoke and expiry put the identity on a ban list (`Denied`). Sign-in refuses it even if a rule still matches. `asp unban <server> <identity>` lifts it; a new explicit invite also lifts it. `asp members` shows the list. Google `bob+tag@corp.com` becomes `google:bob@corp.com`. At most 500 members. | `internal/members/members.go`, `internal/members/sso.go`, `internal/sso/google.go`, `internal/cli/members.go` |
| M2 setAdmin ignored errors | `setAdmin` returns errors. A failed promotion or demotion fails the call, so the stored role never lies. "Not a member" from `gpasswd` is fine. | `internal/members/accounts.go` |
| M3 rate limit | Polls (`login.poll`) have their own budget of 60 a minute, separate from the 12 a minute for everything else. IPv6 counts by /64. Idle addresses are swept once a minute, not on every request. | `internal/enroll/enroll.go` |
| M4 pending slots | A handle never polled ends after 2 minutes. The per-address cap counts IPv6 by /64 and is checked again after the provider call. | `internal/sso/login.go` |
| M5 device-code phishing | A sign-in of an existing member from a new address raises a `login_new_ip` alert. The cert serial is in the login audit event. | `internal/sso/login.go`, `internal/members/sso.go` |
| M6 members own keys | Covered by H3 (keys live in a root-owned directory). Not changed here. | — |
| M7 identity collision | Email invites store `email:<address>`, lowercase. A `:` in the local part is refused. | `internal/members/members.go` |
| M8 name squatting | New names skip the configured owner names, existing unix users and groups, and a longer list of service names (postgres, www-data, git, ubuntu, docker and more). | `internal/members/members.go`, `internal/members/accounts.go`, `internal/svc/svc.go`, `internal/daemon/daemon.go` |
| M9 response cut off | One sign-in poll has a 30 s budget; the endpoint write timeout is 45 s. | `internal/sso/login.go`, `internal/enroll/enroll.go` |
| M10 join user name | `asp join` checks the server-sent user name like `asp login` does; a leading `-` is refused. | `internal/cli/join.go` |

## Low

| Item | Fix |
|---|---|
| L1 not wired | Done. See below. |
| L2 guest names | A guest cannot use the owner's name or a name already in the session (any case). The code stays valid after that refusal. |
| L3 address-bound share certs | Not done. Binding to one address breaks guests behind changing NAT. |
| L4 pin length | Not done. A longer pin changes the code format every client already uses. |
| L5 cert regenerated | A damaged or unreadable enrollment cert now stops aspd instead of making a new pin. |
| L6 CA key | Created with exclusive create. An existing key must be a plain file with mode 600 (Linux and Mac). |
| L7 Ensure key check | `Ensure` accepts only lines that parse as a bare key with no options. |
| L8 created.json | The uid of each created account is stored. A reused name with another uid is not treated as aspd's. A name whose account is gone is dropped. |
| L9 sudo after disable | `Disable` also removes sudo or wheel membership. |
| L10 sweep | Covered by H1 (principals check). |
| L11 audit gaps | An admin allow rule raises a `role_admin` alert. Cert serial logged on sign-in. |
| L12 org rules | `asp allow` warns that everyone the rule matches can get an account. |
| L13, L14 | Notes only. No code change. |

## Not wired (L1)

- **Secret store**: new `secrets.FileStore`. Values are sealed with AES-256-GCM; the name is bound to the value, so values cannot be swapped. The key is a separate 0600 file. Files: `<state>/secrets/secrets.json` and `secrets.key`. `List` shows masked values only.
- **Shield (first part)**: new `internal/shield` in-memory counter. 10 failures in 10 minutes block an address at the enrollment endpoint for 15 minutes. Loopback and admin addresses are never blocked. IPv6 counts by /64. A block raises a `failed_burst` alert. It does not touch the firewall or read sshd logs yet (rest of Phase 5).
- **Alerts**: they already go to the activity log. Email and webhook delivery need the mailer (Phase 5), so not done.
- Wiring is in `cmd/aspd/wiring.go`, run before every other component.

## Tests added

`internal/members/medium_test.go`, `internal/sso/medium_test.go`, `internal/enroll/limits_test.go`, `internal/share/names_test.go`, `internal/secrets/file_test.go`, `internal/shield/shield_test.go`. Existing account tests now use real keys (Ensure checks them) and expect the new sudo step in Disable.

## Checks run (Windows PC)

- `go build ./...` and `go vet ./...`: clean. Also clean with GOOS=linux and GOOS=darwin.
- `go test -count=1 ./...`: all packages ok.

## Not run

No Linux here. Not run: real `useradd`, `usermod`, `gpasswd` (the "not a member" text check in M2 is from gpasswd's usual message), file modes on Linux (L6, secret key), real GitHub and Google answers.
