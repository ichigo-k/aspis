# Phase 3 members slice: report

## What was built

| File | What it does |
|---|---|
| `internal/members/accounts.go` | `unixAccounts` (implements `Accounts`). Runs `useradd`, `usermod`, `gpasswd`, `pkill` with argv lists, never a shell. Command runner, user lookup, group lookup, chown and OS are injectable fields. |
| `internal/members/github.go` | `githubKeys(ctx,user)`. Fetches `<githubBase>/<user>.keys`. 10s timeout, 64KB limit, https only, redirects only to the same host. `githubBase` is a package var for tests. |
| `internal/members/members.go` | One line changed: `unixAccounts{Path: d.Path("members","created.json")}`. Nothing else, so the owner/admin rules are unchanged. |
| `cmd/aspd/members.go` | Blank import of `aspis/internal/members`. |
| `internal/cli/members.go` | `asp members`, `role`, `revoke`, `invite`, `accept`. |
| `internal/cli/commands.go` | Removed the 5 stub lines (members, role, revoke, invite, accept). `configure`, `login`, `allow` stay stubs. |
| tests | `internal/members/members_test.go`, `accounts_test.go`, `internal/cli/members_test.go`, `members_enroll_test.go`. |

### unixAccounts rules
- Name must match `nameRe` and not be reserved (root, sshd, daemon, ...).
- An existing account is only touched if aspd created it. Created names are saved in `<StateDir>/members/created.json`. Otherwise Ensure and Disable refuse.
- Create: `useradd -m -s /bin/bash -- name`.
- Keys: `~/.ssh` mode 0700, `authorized_keys` mode 0600, chown to the user. The file is written to a temp file and renamed, so a symlink planted by the user is replaced and never followed.
- Admin: `usermod -aG sudo` (or `wheel` if no `sudo` group). Not admin: `gpasswd -d` from both groups, errors ignored.
- Disable: empty `authorized_keys`, `usermod -L`, `pkill -KILL -u` (error ignored).
- Windows or other OS: error "members need a Linux/Mac server".

### CLI
- `asp members <server>`, `asp role <server> <member> user|admin`, `asp revoke <server> <member>`.
- `asp invite <server> <github:user|email> [--role user|admin] [--for 7d]`. Prints the code and `asp accept CODE.PIN@<host>`. Adds `--enroll-port N` when the port is not 7443.
- `asp accept <code>@<host>[:port] [--enroll-port N]`. Uses `~/.ssh/id_ed25519` (reads `.pub`, or derives it from the private key). If none exists, makes one (private 0600, `.pub` 0644). Posts kind `accept`, then saves the server with user = result user, host = given host, name from the result `server` (made valid and free, with `-2`, `-3`... on clash).

## Tests (exact names)

`internal/members`:
TestGithubInviteCreatesMemberAndStripsKeyOptions, TestEmailInviteAcceptSingleUse, TestWrongAndExpiredCode, TestCodeNotStoredInPlainText, TestEnsureFailureOnAcceptKeepsCodeValid, TestAdminRulesNeedOwner, TestRevokeDisables, TestSweepAndLookupExpired, TestNameCollisionAndReserved, TestInviteBadInput, TestParseFor, TestGithubInviteFetchError, TestUnixAccountsCreateAndKeys, TestUnixAccountsWheelWhenNoSudo, TestUnixAccountsRefuseForeignAndBadNames, TestUnixAccountsDisable, TestUnixAccountsWindows, TestGithubKeysFetch.

`internal/cli`:
TestMembersListRoleRevoke, TestMembersCommandsRejectBadInput, TestInviteGithubAndEmailOutput, TestAcceptEnrollsSavesServerAndMakesKey, TestAcceptUsesExistingKeyAndPicksFreeName, TestAcceptWrongPinAndReuse.

## Command results (run on this Windows PC)

```
gofmt -l internal cmd      -> no output (clean)
go vet ./...               -> no output (pass)
go test -count=1 ./...     -> all packages ok
  ok aspis/cmd/aspd, auditlog, ca, cli, daemon, enroll, members, model, rpc,
     session, share, sshconfig, store, transfer
  (no test files: cmd/asp, mailer, secrets, sshx, svc)
GOOS=linux   go build ./cmd/...  -> exit 0
GOOS=darwin  go build ./cmd/...  -> exit 0
GOOS=windows go build ./cmd/...  -> exit 0
```

No change was needed in `internal/session`, `internal/share`, `internal/enroll`, `internal/svc`.

## Known limits

- The real `useradd`, `usermod`, `gpasswd`, `pkill` path has not run. This PC has no Linux. Tests use a fake runner and check the exact argument lists and the files written. Run it once on a Linux box: `asp invite <server> github:<you>`, then log in.
- `os.Chown` and file modes are faked or not enforced on Windows. Mode checks only run on Linux/Mac.
- If `useradd` works but saving `created.json` fails, the account is left without a record. aspd then refuses to manage it (safe side).
- `Disable` locks the account and empties keys but does not delete the account or home.
- `asp accept` does not write the server's SSH host key to `known_hosts` (the first `ssh` asks to confirm). The result carries `host_key`, so this can be added later.
- Host and `--enroll-port` handling: an IPv6 address needs `--enroll-port` (the `host:port` form is for names and IPv4).
- A passphrase-protected `id_ed25519` without a `.pub` file is refused with a hint.
- Admin sudo group uses `sudo` if that group exists, else `wheel`. macOS has neither (it uses `admin`), so admin on macOS does not grant sudo yet.
- Nothing was committed.
