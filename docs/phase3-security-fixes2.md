# Phase 3 security fixes, round 2 (N1, N2, N3)

Not committed. Only N1, N2 and N3 from `docs/phase3-security-recheck.md` were touched.

## N1. CanLogin fails open when created.json is missing: FIXED

- `internal/members/members.go` `CanLogin` now refuses when: the state dir is missing or not a folder; `created.json` cannot be read; or `created.json` is missing while `members.json` exists (the list of aspd accounts was lost). A fresh server (state dir, no members file, no accounts yet) still lets the owner in.
- `cmd/aspd/sshd.go`: the drop-in line is now `AuthorizedPrincipalsCommand "<aspd>" principals --state "<state dir>" %u`. sshd runs the command with an empty environment, so the state dir no longer depends on `ASPD_STATE`. `runPrincipals` takes `--state <dir> <user>` (the old one-argument form still works by hand, using `LoadConfig`).
- `dropInText` now quotes the CA, aspd and state paths and refuses a path that is not absolute or holds a quote, backslash, newline or NUL (this also covers the N7 quoting gap). It returns `(string, error)`.
- Re-run `sudo aspd setup-sshd --apply` on each server; the old drop-in text differs, so it is rewritten. Then reload sshd.

## N2. Revoke and the home authorized_keys: FIXED (unlink, Lstat-checked)

Choice: after the account is locked (`usermod -L -e 1`) and its processes are killed, `Disable` calls `removeHomeKeys` (`internal/members/accounts.go`). It unlinks `~/.ssh/authorized_keys` only if the home folder and `.ssh` are each a real directory (Lstat, so a symlink is not followed). The last name is unlinked, never opened or written, so a link or hard link at that name cannot make root change another file.

Why not write or truncate: a write could follow member-made links. Why not only rely on the lock: a pre-fix member's key lives in the home file and the lock alone depends on sshd checking account expiry. The lock, expiry and the principals command remain the main stop. The unlink is an extra layer, so odd paths (a link as `.ssh`) are skipped and never fail the revoke.

Limit (comment `shortcut:` in code): Lstat then unlink is not atomic. The account is locked and killed first, so the member cannot swap the path in between.

Not done: removing `.ssh/authorized_keys` from `AuthorizedKeysFile` in the drop-in. That would cut off every existing user, not only members.

## N3. unshare did not ban absent guests: FIXED

- New keeper request modes `close` and `open` (`internal/session/proto.go`, `host.go`). `close` sets a per-session flag, refuses every guest attach ("this session is no longer shared") and disconnects guests now attached. `open` clears it.
- `svc.Sessions` gets `SetGuestsOpen(owner, session, open)` (`internal/svc/svc.go`, `internal/session/manager.go`).
- `share.Unshare` closes the session first, then kicks guests as before. `share.Create` (a new share) reopens it.
- Limit: after a new share, an old unredeemed guest certificate (up to 30 minutes) works again for guests who were not kicked by name. Kicked names stay banned.

## Files

`internal/members/members.go`, `internal/members/accounts.go`, `cmd/aspd/sshd.go`, `internal/session/{proto,host,manager}.go`, `internal/svc/svc.go`, `internal/share/share.go`.
Test helpers updated: `internal/cli/join_test.go`, `internal/share/share_test.go`, `cmd/aspd/sshd_test.go`.

## Tests added

- `TestCanLoginMissingStateFailsClosed` (members): missing state dir, members.json without created.json, unreadable created.json, fresh dir.
- `TestDisableRemovesHomeKeysSafely` (members): home file removed; a `.ssh` link to another folder leaves the target intact (skips if symlinks are not allowed).
- `TestDropInAsksAspdForPrincipals`, `TestDropInQuotesPaths`, `TestPrincipalsUsesStateArg` (cmd/aspd).
- `TestCloseRefusesUnconnectedGuests` (session): close kicks the attached guest, refuses a never-seen guest, open lets guests in again.
- `TestUnshareClosesWithNoGuestsAndReshareOpens`, and `TestUnshareKicksAndCancelsInvites` extended (share).

## Checks

`gofmt -l internal cmd` empty; `go vet ./...` clean; `go test -count=1 ./...` all ok; builds for linux, darwin, windows ok.

## Untested

- Real sshd running the quoted drop-in with `--state`; sshd's quote handling is from OpenSSH docs.
- Real `usermod`, `pkill` and the home-file removal on Linux. The symlink test used the fake account layer on this Windows PC.
- Pre-fix members: not migrated (N4). Their home key file is removed on the next revoke only.
- Other findings (N4 to N8, M1 to M10) were not touched.
