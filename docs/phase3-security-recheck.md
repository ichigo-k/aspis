# Phase 3 security re-check (H1, H2, H3)

Reviewer note: read-only re-review of the fixes in `docs/phase3-security-fixes.md`. I wrote none of this code. No source was changed, committed or pushed. Date: 2026-11-27.
Method: read the code and tests. I did not run Linux paths (useradd, usermod, sshd), so sshd behaviour below is from OpenSSH documentation and is marked SUSPECTED where I could not prove it.

## Verdict

| Finding | Result |
|---|---|
| H1 revoke / expiry / kick | **Mostly closed.** Revoke and expiry work through the principals command. One fail-open path found (N1). Kick is closed for a connected guest; `unshare` leaves a gap (N3). |
| H2 GitHub identity by login | **Closed** for new sign-ins, rules and invites. Old data is not migrated (N4, N5). |
| H3 root writes through member paths | **Closed** for writes. Side effect: revoke no longer clears the home key file (N2). |

New findings: 1 medium-high (N1), 2 medium (N2, N3), 3 low (N4, N5, N6), 2 notes (N7, N8). No new critical issue.

---

## H1: CLOSED, with conditions

Evidence that it works:

- `cmd/aspd/sshd.go:44-50` `dropInText` writes `AuthorizedPrincipalsCommand <aspd> principals %u` and `AuthorizedPrincipalsCommandUser root`. Test `cmd/aspd/principals_test.go:9-20`.
- `cmd/aspd/sshd.go:62-74` `runPrincipals` prints the name only if `members.CanLogin` says yes. Input handling is safe: exactly one argument, non-empty, no space, tab, CR, LF or NUL (line 63). sshd runs the program with an argument list, not a shell, and passes `%u` only for a user that exists, so there is no injection path. The name is printed back verbatim only after that check. Test `principals_test.go:22-28`.
- `internal/members/members.go:504-528` `CanLogin`: an aspd-created account passes only if a member with that name exists and is not expired (lines 518-527). Revoke removes the member (`members.go:439-461`), so it fails at the next login. Test `fixes_test.go:20-65` covers current, expired, revoked, owner and a broken members file.
- `internal/members/accounts.go:253` `Disable` runs `usermod -L -e 1`. Account expiry is checked by sshd itself and by PAM, so this is a real second layer for plain-key logins (SUSPECTED on exact sshd build; not run here). If `usermod` fails, `Disable` returns the error and `remove` keeps the member (`members.go:448-450`), so it fails loud, not silent.
- Kick: `internal/session/host.go:256-266` sets `banned[guest]`, checked at `host.go:316`. The guest name comes from the forced command inside the certificate (`share.go:201,216`, `cmd/aspd/guest.go:28,56`), so a guest cannot change it. A name is banned even if that guest is not connected at that moment (`kick` sets the flag before it looks for clients). Test `TestKickIsSticky` was reported by the author; I read the host code, not the test body.

### N1. `CanLogin` fails OPEN when `created.json` is missing (MEDIUM-HIGH, CONFIRMED in code)

- `members.go:506`: `store.Load(...) != nil` is the only check. `store.Load` returns `nil` for a missing file (`internal/store/store.go:47`). A missing `created.json` then gives an empty list, `ours` stays false, and line 515-517 returns **true** for every name.
- `docs/phase3-security-fixes.md` says "a missing or unreadable file means refuse". That is true only for unreadable or broken files. The test `TestCanLogin` only breaks `members.json`, never removes `created.json`.
- When it bites: sshd runs the principals command with a clean environment, so `ASPD_STATE` is not set. `daemon.LoadConfig` (`internal/daemon/daemon.go:52-57`) then uses `/var/lib/aspd`. If the real daemon uses another state dir (set by `ASPD_STATE` in its service file), the command reads an empty dir, `CanLogin` returns true for everyone, and revoke and expiry stop working for certificates. Nothing warns anyone.
- Fix: treat a missing `created.json` as "refuse" unless the state dir has no aspd accounts at all (for example: refuse when `members.json` exists but `created.json` does not, or when the state dir itself is absent). Better: have `setup-sshd` write the state dir into the drop-in (`principals --state <dir> %u`) and add a test for the missing-file case.

### N3. `unshare` does not ban guests who are not connected right now (MEDIUM, CONFIRMED)

- `internal/share/share.go:260-283` `Unshare` kicks only names from `Sessions.Guests` (people connected at that moment). A guest whose connection dropped, or who is reconnecting, is not banned. Their certificate lives up to 30 minutes (`DefaultTTL`) and the session is still alive, so they can attach again after the owner said "unshare".
- Plain `share kick <name>` is fine (the ban is set even for an absent name).
- Fix: keep a per-session "closed to guests" flag in the host that `Unshare` sets, and have `host.go:316` refuse every guest while it is set.

### N6. Kick ban is by name only, in memory only (LOW)

- Two guests may pick the same name (`Redeem` has no uniqueness check). Kicking one bans the other. The ban ends with the session. Acceptable; mention in the docs.

## H2: CLOSED

- `internal/sso/github.go:27-42`: identity is `github:<numeric id>` from `GET /user`; `u.ID <= 0` is refused. The login is only a hint.
- `internal/sso/login.go:239-243`: a user rule matches only `e.ID != "" && id.ID == "github:"+e.ID`. A rule without an id never matches (fail closed). Org rules use the login from the token holder (`login.go:246`, `github.go:44-52`), which GitHub itself vouches for.
- `internal/sso/sso.go:194-203,218`: adding a user rule resolves and pins the id; if lookup fails, the rule is not added. `ResolveUser` is wired in production (`sso.go:87`).
- `internal/members/members.go:229-250`: key invites store `github:<id>` and fail if the id cannot be read. `members/github.go:80-116` checks `https`, no redirects, size cap, and that the returned login equals the asked login.
- `internal/members/sso.go:33`: members are matched on the identity string only. A new owner of a freed login has a new id, so gets a new account (`pickName` avoids the taken name, `members.go:149`).
- Tests named by the author cover reused login, org newcomer and rule without id. I read the code paths; I did not rerun the tests.

Residual, not a hole:

### N4. Old members and old rules are not migrated (LOW, CONFIRMED)

- Members created before the fix carry `Identity = "github:<login>"`. After the fix a returning person signs in as `github:<id>`, matches no member, and gets a **second** account (`alice2`). The old account stays, with its old keys, and is never matched again. Nothing lists it as stale.
- Old allow rules have no `ID` and never match, so those people are locked out until an admin runs `allow` again. Safe, but it can look like an outage.
- Fix: a one-time migration, or an admin command that lists members whose identity is not `github:<digits>`. Add the note to the deploy steps.

### N5. Pin happens at rule-add time (LOW, by design)

- If a hostile person already holds the login when an admin adds the rule, the rule pins the wrong id. Inherent to a name-to-id step; the admin should type the name from a trusted source.

## H3: CLOSED

- `internal/members/accounts.go:189-231` `writeKeys`: only a root-owned dir is used. It requires an absolute dir and a name matching `nameRe` (line 191), uses `Lstat` and refuses a non-directory or symlink (197-203), checks owner equals the process uid and no group/other write (`keysdir_unix.go:13-21`), then temp file in the same dir, chmod 0644, rename over `<dir>/<name>` (210-230). A planted link at the final name is replaced, not followed. Nothing in a member's home is created, chmod-ed, chown-ed or renamed any more (the `Chown` hook is gone).
- Key file mode 0644 is fine: it holds public keys. The `%u` file is read by sshd, which also needs the dir and parents to be root-owned and not writable. `/etc/ssh` is root-owned on normal systems.
- Small gaps, no exploit: `os.MkdirAll` on line 194 runs before `Lstat`, so if a parent path is not root-controlled it is still followed. `/etc/ssh` is root-only, so I rate this none in practice. The check-then-`Chmod(dir)` (207) is on a directory already verified as ours.
- Tests: `fixes_test.go:169,184` (symlinked dir refused, relative dir refused) ran on a Windows junction only. The file-link test skips on Windows. `keysdir_unix.go` never ran. Run them on Linux before relying on this.

### N2. Revoke no longer clears the key file in the member's home (MEDIUM, CONFIRMED)

- Before the fix `Disable` emptied `~/.ssh/authorized_keys`. Now `Disable` (`accounts.go:248`) empties only the file in the key dir. The home file is not touched, and the drop-in keeps honouring it (`sshd.go:49`: `.ssh/authorized_keys` is still listed).
- Who is affected: members created before this change (their keys are in the home file and are not migrated), and any key a member adds to their own home (the old M6 finding).
- What still stops them: `usermod -L -e 1` (line 253). So revoke now rests on account expiry alone for these logins. If a server's sshd does not check account expiry (no PAM account stage, shadow support off), a revoked pre-fix member can still log in with a key.
- Fix: drop `.ssh/authorized_keys` from `AuthorizedKeysFile` once members are migrated (or set it to the key dir only for aspd accounts), or run `AuthorizedKeysCommand` that applies the same `CanLogin` rule. Also test on a real server: revoke a pre-fix member, then try a key login.

### N7. Principals command depends on environment and install path (NOTE, availability)

- State dir comes from `ASPD_STATE` (see N1). The program must be root-owned with root-owned parent dirs, or sshd refuses to run it and every certificate login fails (SUSPECTED, standard sshd rule). `setup-sshd` runs `sshd -t`, which checks syntax, not this. An aspd path with a space would also split the drop-in line (`sshd.go:47`, no quoting).
- Fix: `setup-sshd --apply` should refuse a path that is not root-owned, and quote the path.

### N8. `CanLogin` passes any account aspd did not create (NOTE)

- `members.go:515-517` returns true for names not in `created.json` (this is how the owner's share certificates work). So the principals command is not a general gate: it only judges aspd-made accounts. Safe today because the CA only signs a member name or a session owner name (`login.go:293`, `share.go:214`). It becomes a hole if the CA ever signs a principal chosen by a client.

---

## Not checked

- Linux behaviour (real useradd/usermod, sshd with the drop-in, `keysdir_unix.go`), real GitHub answers, and a rerun of the test suite. Items marked SUSPECTED above depend on this.
- Medium and low findings M1-M10 from the first review were out of scope and not re-read.

## Fix order

1. N1 (fail-open), with a test.
2. N2 (revoke and the home key file).
3. N3 (`unshare` ban).
4. N4, N7 in the deploy notes and `setup-sshd` checks.
