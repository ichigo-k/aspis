# Phase 3 security fixes (H1, H2, H3)

Fixes for the three HIGH findings in `docs/phase3-security-review.md`. Medium and low findings were not touched. Nothing is committed.

## H1. Revoke, expiry and kick stop access

**What changed**

- New `aspd principals <user>` command, used by sshd as `AuthorizedPrincipalsCommand`. At every certificate login it prints the user name only if the account may log in. Prints nothing (sshd refuses) if not.
- Rule (`members.CanLogin`): an account aspd did not create (the owner, for share certificates) passes. An account aspd created passes only while it is a current, unexpired member. A missing or unreadable file means refuse.
- `aspd setup-sshd` drop-in now also writes `AuthorizedPrincipalsCommand <aspd path> principals %u` and `AuthorizedPrincipalsCommandUser root` (root, because aspd must read its own state and sshd requires a root-owned program).
- `Disable` now runs `usermod -L -e 1` (lock and expire the account) as a second layer.
- Kick is sticky: the session keeper remembers kicked guest names and refuses them for the rest of that session. The guest name is fixed inside the certificate's forced command, so the same certificate cannot re-attach.

**Files**: `internal/members/members.go` (CanLogin, init), `internal/members/accounts.go` (Disable), `cmd/aspd/sshd.go` (principals command, drop-in), `internal/session/host.go` (ban list).

**Tests added**: `TestCanLogin` (members, expiry, revoke, owner passes, broken file fails closed), `TestDropInAsksAspdForPrincipals`, `TestPrincipalsRejectsBadArgs`, `TestKickIsSticky`. `TestUnixAccountsDisable` updated for `-e 1`.

## H2. GitHub users are identified by numeric ID

**What changed**

- Sign-in identity is `github:<numeric id>` from `GET /user` (`id` must be > 0). The login is kept only as a name hint.
- `github:<user>` allow rules store the numeric id when the rule is added (`AllowEntry.ID`, one public API call, `members.GitHubUserID`). Matching uses the id. A rule with no id never matches.
- GitHub key invites (`asp invite github:<name>`) look up the id first and store `github:<id>` as the member identity. If the lookup is not available, the invite fails.
- A person who takes a freed or renamed login has a different id, so they match no rule and never receive the old member's account. An org-rule newcomer gets their own new account. A renamed real owner keeps the account.

**Files**: `internal/sso/github.go`, `internal/sso/login.go` (match), `internal/sso/sso.go` (AddRule, ResolveUser), `internal/sso/provider.go` (comment), `internal/members/github.go` (GitHubUserID), `internal/members/members.go` (FetchID, Invite), `internal/members/sso.go` (comment), `internal/model/model.go` (AllowEntry.ID).

**Tests added**: `TestGitHubReusedLoginGetsNothing`, `TestOrgRuleNewcomerWithOldLoginGetsOwnAccount`, `TestRuleWithoutIDNeverMatches`, `TestAddUserRulePinsID` (sso); `TestGitHubInviteStoresNumericID`, `TestGitHubUserID` (members). Existing sso tests and fakes updated to numeric ids.

## H3. Root no longer writes through member-controlled paths

**What changed**

- Keys are written to a root-owned directory (`members.KeysDir`, default `/etc/ssh/aspd-keys`), one file per member (`<dir>/<name>`, mode 0644). aspd no longer creates, chmods, chowns or renames anything inside a member's home.
- The key directory is checked with `Lstat`: a symlink or non-directory is refused. On Linux and Mac it must also be owned by the account running aspd and not writable by group or others.
- The file is written to a temp name in that directory and renamed over the final name, so a link planted at the final name is replaced, not followed. The member name must match the strict name pattern (no path characters).
- The sshd drop-in adds `AuthorizedKeysFile .ssh/authorized_keys /etc/ssh/aspd-keys/%u`, so the default file still works and the new directory is read too.
- The `Chown` hook of `unixAccounts` was removed (not needed: files are root-owned).

**Files**: `internal/members/accounts.go`, `internal/members/keysdir_unix.go`, `internal/members/keysdir_windows.go`, `cmd/aspd/sshd.go`.

**Tests added** (`internal/members/fixes_test.go`): `TestKeysNeverWrittenInsideHome` (`~/.ssh` is a link to a decoy; decoy stays empty), `TestPlantedLinkAtKeyFileIsReplacedNotFollowed`, `TestKeysDirThatIsASymlinkIsRefused`, `TestKeysDirMustBeAbsolute`. Account tests updated for the new key location.

## Checks run (Windows PC)

- `gofmt -l` on the repo: only files under `.claude/worktrees/` are listed (not part of this work).
- `go vet ./...`: clean.
- `go test -count=1 ./...`: all packages `ok`.
- `go build ./...` and `go vet ./...` with `GOOS` set to linux, darwin and windows: clean.

## Not run or untested

- No Linux here. Not run: real `useradd`/`usermod`, real sshd with `AuthorizedPrincipalsCommand`, `sshd -t` on the new drop-in, the root-ownership check (`keysdir_unix.go` compiles for linux and darwin but never ran).
- `TestPlantedLinkAtKeyFileIsReplacedNotFollowed` skips on this PC (file symlinks need a privilege). The directory-link tests ran using a Windows junction, which is not the same as a Linux symlink. Run them on Linux.
- Not checked: real GitHub API answers for `/user` and `/users/<login>`; OpenSSH's behaviour on `usermod -e 1`.
- Not tested: the race itself (a member swapping a path while root writes). It is removed by design, not by test.

## Known limits and things to do on deploy

- Run `sudo aspd setup-sshd --apply` again and reload sshd so the new lines apply. Until then H1 is not active. `aspd` must run as root so it can create `/etc/ssh/aspd-keys`.
- Members created before this change keep keys in their home file; they are not migrated. Re-running `members role` for them (which calls `Ensure`) writes the new key file.
- A kicked guest name is banned until that session ends. To let the same person back in, invite them under a different guest name.
- The home `~/.ssh/authorized_keys` is still honored (finding M6, not in scope). After revoke, the account is locked and expired, and certificate logins are refused, but a plain key a member added themselves is stopped only by the account expiry.
- A key invite looks up the id and then the keys in two calls; a rename between them is possible but needs perfect timing. The id lookups are unauthenticated GitHub calls and can hit the rate limit.
- The principals command runs as root and reads aspd's state files directly. Its only input is the user name sshd passes.
