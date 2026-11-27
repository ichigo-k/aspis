# Phase 3 security review (sign-in, members, enrollment, share)

Reviewer note: read-only review. No source file was changed. Date: 2026-11-27.
Scope: `internal/sso`, `internal/members`, `internal/enroll`, `internal/share`, `internal/cli/sso.go`, `internal/cli/join.go`, `internal/ca`, `cmd/aspd` (sshd setup, guest), plus the pieces they lean on (`internal/svc`, `internal/daemon`, `internal/session/host.go`, `internal/auditlog`).
Not found in the tree: any code that sets `Deps.Secrets`, `Deps.Shield` or `Deps.Alerts`. See finding L1.

Build and tests, run once on the current working tree:

- `go build ./...` : exit 0, no output.
- `go test -count=1 ./...` : exit 0. Every package with tests says `ok` (aspd, auditlog, ca, cli, daemon, enroll, members, model, rpc, session, share, sshconfig, sso, store, transfer). No failures.
- The Linux-only paths (useradd, usermod, sshd, PTY) did not run here (Windows dev box). Findings about them come from reading the code.

Labels: **CONFIRMED** = visible in the code as written. **SUSPECTED** = depends on how sshd, the distro or timing behaves; not proven here.

## Verdict

**OPEN CRITICAL/HIGH: 3** (0 critical, 3 high)

Ranked fix list:

1. H1: make revoke, expiry and kick real for certificates (sshd `AuthorizedPrincipalsCommand` that asks aspd, and a rejoin ban for kicked guests).
2. H2: key GitHub identity by the numeric GitHub id, not the login name.
3. H3: stop aspd (root) from following symlinks in a member's home when it writes keys. Best fix: keep authorized keys in a root-owned directory.
4. M1: durable revoke (deny list) and plus-address handling for Google rules.
5. M2: setAdmin must not ignore errors.
6. M3: rate limit that does not let one NAT or one /64 block everyone, and does not starve polling.
7. M4: pending sign-in slots can be filled by a stranger; shorten and aggregate.
8. M5: alert on every SSO sign-in of an existing member (device-code phishing).
9. M6 to M10 and the low items.

---

## What looks good (checked, no flaw found)

- **Default deny on sign-in.** A certificate is only issued after the provider confirms the person AND an allow rule matches (`match` in `internal/sso/login.go`). No rules means no access. Org membership counts only when the state is `active`; `pending` is refused. A 403 or 404 from GitHub is "not a member".
- **Handle single use.** `Poll` takes the handle under a lock, marks it busy, and drops it once the provider says the person finished. A second poll at the same moment gets "pending" and never reaches the provider. Handles are 128 random bits, live at most 15 minutes. Test `TestHandleSingleUse` and `TestDeniedHandleIsDead` pass.
- **Invite codes.** Email invites are 120 bits, share codes 80 bits, both stored as SHA-256 only and compared in constant time. They are removed inside the same locked update that creates the account, so two people cannot both win one code (the store lock is per path inside the one aspd process).
- **device_code and client secret.** The device code lives only in memory (`login` struct) and is not in `StartResult`. The client secret goes to the secret store only and is sent only to the provider over https. Provider errors are cut down to a short fixed code (`providerError`), and `call` never puts the URL or body in an error. Redirects are not followed. Response size is capped at 1 MiB, timeout 10 s.
- **Google.** `hd` and `email_verified` come from the provider's userinfo answer, not from the client. Domain rule needs verified email AND email domain equal to the rule AND `hd` equal to the rule. A personal Gmail has no `hd`, so a rule for `gmail.com` never matches. The email regex is ASCII only, so look-alike (unicode) domains fail. The split is on the last `@`, and the local part cannot hold `@`.
- **GitHub case.** Login is lowercased before matching; rule values are lowercased on entry.
- **Account safety basics.** `useradd` gets `--`; names must match a strict pattern and not be in the reserved list. `Ensure` and `Disable` refuse any account not recorded in `created.json`, so root and system users are never touched (they could not be recorded). Keys are checked for newlines. The authorized_keys file is written to a temp file and renamed, so a planted symlink at the file itself is replaced, not followed. Keys from invites are re-encoded from parsed keys, which drops options such as `command=`.
- **Admin creation.** Only the owner can create an admin (invite, role change, allow rule). A non-owner cannot change or remove an admin member or an admin rule. Owner cannot be a member, so an admin cannot demote the owner.
- **Certificates.** SSO cert: principal is the member name only, TTL 12 h (cut to the member's expiry), `permit-pty` only. No agent, forwarding, X11 or user-rc. CA refuses TTL over 7 days. Serial is random. Share cert: principal is the owner, TTL at most 30 min, force-command set, same limited extensions.
- **Enrollment endpoint.** TLS 1.3 only. One POST route, 16 KiB body cap, header and read/write timeouts, header cap 8 KiB. The peer address comes from the TCP socket; `X-Forwarded-For` is not read anywhere. Client side: TLS 1.3, `InsecureSkipVerify` is paired with a pin check on the leaf certificate (correct pattern), the pin must be 16 characters, there is no trust on first use without a pin typed by the user, and a changed pin is refused and never overwritten. The pin file is written 0600 via temp and rename.
- **Audit log.** Values under keys that look like secret/password/token/key/private/credential/code are replaced with `[redacted]`. Events exist for: enroll, key_added, role_change, revoke, expire, invite, login, login_failed, settings (sso configure, allow add and remove), share actions, alerts.
- **CLI.** Secret is never accepted on the command line (`--secret=` is refused; hidden prompt or stdin). Server-sent text is stripped of control characters before printing. Temp key dirs are 0700 and removed (asp runs ssh as a child, not by replacing itself, so the cleanup does run).

---

## HIGH

### H1. Revoke, expiry and kick do not stop an already-issued certificate (CONFIRMED gap, SUSPECTED sshd behaviour)

- Where: `internal/members/accounts.go` `Disable`; `internal/members/members.go` `remove`, `Sweep`; `internal/sso/login.go` `issue`; `cmd/aspd/sshd.go` (drop-in only sets `TrustedUserCAKeys`); `internal/session/host.go` `kick`.
- Facts: nothing in the tree uses `RevokedKeys`, `AuthorizedPrincipalsFile` or `AuthorizedPrincipalsCommand`. A certificate is accepted by sshd for its whole life if the CA signed it and the principal equals the unix user name. `Disable` empties authorized_keys, runs `usermod -L`, and kills the user's processes. `usermod -L` locks only the password. On many Linux setups sshd still lets a key or certificate login through a password-locked account.
- Exploit: a person signs in (12 h cert). An admin revokes them. They run `ssh` again with the same cert and key and get a new shell as the revoked account. Same for a member whose time grant ended (`Sweep`). For shared sessions: the owner kicks a guest; `kick` only closes current connections and keeps no ban, so the guest reconnects with the same cert for up to 30 minutes. The guest picks its own display name, so a ban on name alone is not enough; use the invite id.
- Smallest fix: in the sshd drop-in add `AuthorizedPrincipalsCommand` (run as a locked-down user) that asks aspd "is this user a current member" and prints the user name only when yes. Revoke then works at the next login. Add the invite id to a short-lived "kicked" list in the session keeper and refuse re-attach. Also put the cert serial in the `login` and `share join` audit events, so a key revocation list can be built.
- Also set the account expiry (`usermod -e 1`) and a nologin shell in `Disable`, as a second layer.

### H2. GitHub identity is the login name, so a freed or renamed name inherits the old account (CONFIRMED)

- Where: `internal/sso/github.go` `Identity` (ID is `github:` plus the lowercased login); `internal/members/sso.go` `EnsureSSO` (looks up the member by that string); allow rules are also by name.
- Exploit: Alice (member, maybe admin) renames or deletes her GitHub account. Mallory registers the free name `alice`. Mallory runs `asp login`, passes the rule `github:alice`, and `EnsureSSO` returns Alice's existing member. Mallory gets a cert for Alice's unix account: her home, her files, her sudo group if she is admin. For org rules, the same happens when a departed person's name is taken by a new owner. Also the audit log shows "alice".
- Smallest fix: read the numeric `id` from `GET /user`, use `github:<id>` as the identity, and keep the login only as a display hint. Store the id when the member is created. If a member with the same login already exists under a different id, refuse and alert. For `github:<user>` allow rules, resolve and store the id when the rule is added (one public API call), and match on id.
- The same weakness exists for key invites (`github-keys` members use `github:<name>` and fetch keys by name).

### H3. Root writes keys through a path the member controls (CONFIRMED code, SUSPECTED race)

- Where: `internal/members/accounts.go` `writeKeys` and `writeEmptyKeys`.
- Facts: aspd runs as root (it runs `useradd`). The code checks `~/.ssh` with `Lstat`, then calls `MkdirAll`, `Chmod`, `Chown`, `CreateTemp` and `Rename` on that same path. `Chmod` and `Chown` follow symlinks. The member owns their home, so they can swap `~/.ssh` for a symlink between the check and the use.
- Exploit: a member with a shell loops "replace `~/.ssh` with a symlink to `/root/.ssh`" while an admin triggers `members role` or a key refresh (it calls `Ensure`), or while `Disable` runs. If the swap lands in the gap, root creates its temp file inside `/root/.ssh`, changes its owner to the member and renames it to `authorized_keys`. For invite members, that file holds the member's own key, which gives root login. For other targets, `Chown` on the directory hands it to the member.
- Smallest fix: do not write into the member's home at all. Point sshd at a root-owned directory (`AuthorizedKeysFile /var/lib/aspd/keys/%u` in the drop-in, directory owned by root, mode 0755, files 0644). This also removes M6 (member adds own keys) and the symlink class. If keys must stay in the home: open the directory with no-follow, and use file-descriptor based chown and chmod.

---

## MEDIUM

### M1. Revoke is not durable for rule-based access; Google plus-addresses mint new identities (CONFIRMED)

- Where: `internal/sso/login.go` `Poll` and `match`; `internal/members/members.go` `remove`; test `TestRevokedPersonReEntersOnlyIfStillAllowed` documents it.
- Exploit: admin revokes Bob, who got in through `google:@corp.com` or an org rule. Bob signs in again ten seconds later and gets a fresh account. With Google, `bob+2@corp.com` is a different identity string and the same mailbox, so even a per-identity deny would miss it. Also each alias makes a new unix account (no limit on member count).
- Fix: keep a deny list of identities that `revoke` writes to and `match` checks first. For Google, strip the `+tag` part of the local part before building the identity. Cap the number of members.

### M2. `setAdmin` ignores errors (CONFIRMED)

- Where: `internal/members/accounts.go` `setAdmin` (all `run` results are dropped with `_ =`).
- Impact: a demotion (`members role ... user`) records role "user" in the member file but the `gpasswd -d` may have failed, so the account keeps sudo. Promotion may silently not apply. The audit log and alerts claim the new role.
- Fix: return the error, and check group membership after the change; on demotion failure, fail closed (lock the account).

### M3. Rate limit: one address can lock out everyone behind it, and polling hits the limit (CONFIRMED)

- Where: `internal/enroll/enroll.go` `allow` (12 requests per minute per address, all kinds together); `internal/cli/sso.go` `pollLogin`.
- Polling: the server tells the client to poll every 5 s (GitHub and Google default). That is 12 polls a minute, plus the `login.start` call, so the 13th request in the window is refused. The client copes (it waits 20 s on "too many requests"), but a login is slower than needed, and two people signing in from one office address will keep hitting it.
- Lock-out: an attacker on the same NAT (or any attacker who shares an address with a victim) sends 12 junk requests a minute and every real request from that address gets 429. Bad handles and bad codes also call `RecordFailure`, so when Shield exists the shared address can be blocked outright.
- IPv6: the key is the full address, so one /64 gives an attacker billions of addresses and the limit never bites.
- Memory: the map is cleaned only when it holds more than 4096 addresses, and then by a full scan under the lock on each request. A flood from many addresses grows it and makes each request slower.
- Fix: do not charge polls that carry a live handle against the per-address limit (the per-handle interval already protects the provider). Charge only unknown handles, bad codes and `login.start`. Key IPv6 by /64. Clean the map on a timer. Raise the budget to about 60 a minute for valid handles.

### M4. A stranger can fill the pending sign-in slots (CONFIRMED)

- Where: `internal/sso/login.go` `Start` (50 pending in total, 5 per address, 15 min life).
- Exploit: from ten addresses (or one IPv6 /64) call `login.start` and never poll. All 50 slots are full for 15 minutes and every real person gets "too many sign-ins in progress". Each start also costs one call to the owner's GitHub or Google OAuth app (quota and rate limits at the provider).
- Also (SUSPECTED): the per-address count is read before the provider call and not re-checked after it, only the global count is. With a slow provider, a burst of concurrent starts from one address can pass the per-address cap. A quick concurrent test against the fake provider did not reproduce it (fake answers instantly), so the window is real but unproven.
- Fix: a short life (2 minutes) for a handle that was never polled, count per /64, re-check the per-address cap when inserting, and a global start rate cap.

### M5. Device-code phishing, and no alert for a normal sign-in (CONFIRMED gap)

- Where: `internal/sso/login.go` `issue` (alert only when `created`); the poll takes the public key at poll time.
- Exploit: Mallory runs `asp login` against the server, gets a user code, and talks an allowed person (Carol) into entering it at github.com/login/device. Mallory's poll then returns a cert for Carol's account with Mallory's key. The provider page shows the app name, so a careful user may notice, but there is nothing on the server side to catch it.
- Fix: send an alert (with source IP and key fingerprint) for each sign-in of an existing member, or at least when the IP is new; log the cert serial. Optionally require the first poll to come from the same address as `login.start` (the code already stores the address).

### M6. Members own their `authorized_keys`, so certificate expiry does not bound their access (CONFIRMED design)

- Where: `internal/members/accounts.go`; SSO members are created with an empty file in their own home.
- Exploit: an SSO member adds their own public key to `~/.ssh/authorized_keys` (or `authorized_keys2`, which `Disable` does not clear, plus cron, user systemd units, `~/.ssh/rc`). After the 12 h cert ends, or after the allow rule is removed, they still log in with a plain key. Only `members revoke` (which wipes the file) stops it, and only the main file.
- Fix: same as H3 (root-owned `AuthorizedKeysFile`, with SSO members having an empty file there) and `AuthorizedKeysFile none` for them.

### M7. Email-invite identity can collide with SSO identities (CONFIRMED)

- Where: `internal/members/members.go` `Invite` and `Accept` (`Identity` is the typed email); `internal/members/sso.go` `EnsureSSO` (matches by identity string).
- Exploit: an admin invites the "email" `google:ceo@corp.com`. The email pattern allows `:` in the local part. The code is redeemed with the admin's key, so a member with identity `google:ceo@corp.com` exists. When the real CEO signs in with Google, `EnsureSSO` hands the CEO the account the admin controls (planted files, shell rc, keys in authorized_keys).
- Also: key invites store `github:<Name>` with the case the admin typed, while SSO uses lowercase, so one person can get two accounts.
- Fix: prefix email identities (`email:`) and lowercase everything; refuse `:` in the invite local part; in `EnsureSSO` refuse to match a member whose method is not `sso:*`.

### M8. Unix name squatting, including the owner list (CONFIRMED)

- Where: `internal/members/members.go` `pickName`, `reserved`; `internal/daemon/daemon.go` `Resolve` (owner by name).
- Exploit: the reserved list is short (no `postgres`, `www-data`, `git`, `ubuntu`, `ec2-user`, `mysql`, `deploy`). A GitHub user named `postgres` signs in before the package is installed and gets that account name; the service later reuses it. Worse: `Resolve` gives full owner rights to any unix user whose name is in `Owners`. If an owner name is listed but the account does not exist yet or was deleted, a sign-in with that name creates it and gets owner rights.
- Fix: refuse names in `Owners`, names that exist in the passwd or group database or are in a longer reserved list, and prefix all aspd-made accounts (for example `asp-`).

### M9. Response can be cut off after the handle is spent (CONFIRMED)

- Where: `internal/enroll/enroll.go` (`WriteTimeout` 10 s) against `Poll`, which can make up to four provider calls of 10 s each (token, identity, org, team).
- Impact: on a slow provider the server finishes the work (handle dropped, account created, cert signed) after the connection is already cut. The person sees an error and must start over. Not a security hole, but it burns slots and creates accounts for people who never got a cert.
- Fix: one overall deadline for `Poll` of about 8 s, and a `WriteTimeout` above it.

### M10. `asp join` does not validate the user name the server sends (CONFIRMED)

- Where: `internal/cli/join.go` (`g.User + "@" + host` goes straight into the ssh arguments). `asp login` does check this with `ParseTarget`; join does not.
- Exploit: only a malicious or compromised server whose pin the user trusts: it answers with `User` set to `-oProxyCommand=...`, and ssh runs it on the guest's machine.
- Fix: run the same check as `login`, and put `--` before the target.

---

## LOW

- **L1. Missing wiring.** Nothing in the tree sets `Deps.Secrets`, `Deps.Shield` or `Deps.Alerts`. Effects today: sign-in cannot be configured (it fails closed with "secret store is not available"), `RecordFailure` does nothing, alerts go only to the audit log. When the secret store lands, re-check that it encrypts at rest, writes 0600, and is not readable by members.
- **L2. Guest names are free text and not unique.** A guest can pick the owner's or another guest's name, so "<name> ran:" lines can be forged, and a kick by name removes both. Fix: make the name unique per session, or tag it with the invite id.
- **L3. Share certificates are not bound to an address.** `SourceAddr` is supported by the CA but unused. Binding to the redeemer's address is optional (NAT changes can break it).
- **L4. Pin length.** The pin is the first 80 bits of the certificate hash. A second-preimage search is about 2^80 work, far from cheap but not unreachable for a large attacker. Use 128 bits if codes can carry it.
- **L5. Enrollment certificate silently regenerated** when loading the key pair fails for any reason (`loadOrCreateCert`). A damaged or briefly unreadable file changes the pin and breaks every remembered pin. Fail instead, unless the file is truly missing.
- **L6. CA key creation.** `LoadOrCreate` writes the key with a plain `WriteFile` (no exclusive create) and does not check the mode of an existing key.
- **L7. `Ensure` trusts its callers for key content.** It only rejects newlines. All current callers pass re-encoded keys, so there is no hole today. Add a check inside `Ensure` that each line parses as a bare key.
- **L8. `created.json` is never pruned.** If an account is later deleted by hand and the name is reused by something else, aspd still treats it as its own and may lock it or rewrite its keys.
- **L9. `Disable` leaves sudo membership.** Locked, but the group entry stays; clear it too.
- **L10. Expired-member sweep.** It runs once a minute and retries only on the next tick if `Disable` fails; meanwhile `Lookup` denies the role but keys stay valid (same root cause as H1).
- **L11. Audit gaps.** Adding an allow rule with role admin writes a settings audit event but raises no `role_admin` alert. `sso.configure` by an admin (they hold the settings permission) is audited but not alerted. Cert serial is not logged.
- **L12. Org rules.** Everyone in the named GitHub org (or any person the org's owners invite) gets a shell account. That is the rule's meaning, but it should be said in `asp allow` output, and combined with the missing member cap in M1 it is an account-creation lever for org owners.
- **L13. Stale roles.** An existing member keeps the role they had when created; lowering or removing an admin allow rule does not demote an existing admin (only `members role` does). Documented in the code, but easy to forget.
- **L14. Sudo.** SSO and invite accounts have no password, so sudo for admins only works if the server allows passwordless sudo for the sudo group. If it does, a 12 h SSO certificate is root for 12 h; keep that in mind when setting `AuthorizedPrincipalsCommand` (H1).

---

## Share certificate: force-command boundary (item 6)

- A guest gets a certificate whose principal is the OWNER account, with a force-command `aspd guest <owner> <session> <guest> [ro]`, `permit-pty` only. Inputs in that command are safe: owner is a unix name from the daemon, session passes `ValidName`, the guest name starts with a letter or digit and holds only letters, digits, dot, underscore, hyphen. No shell metacharacters, no leading dash.
- Read-write guest: whatever the guest types goes to the owner's terminal. That is the owner's shell. So a read-write share is equal to giving the guest the owner's account for that session. The "<guest> ran:" line is advice, not a control (the code itself marks edited lines; paste and history tricks are not covered).
- Read-only guest: read-only is chosen by the `aspd guest` process in the Hello message and enforced in the keeper (`host.go`, input frames are dropped). The guest cannot change that argument. The guest does see everything the owner's terminal shows after joining, including secrets typed or printed later.
- If the force-command were bypassed (an sshd that does not apply it, a different cert path, a crash of `aspd guest` that drops to the shell): the guest has the owner's full shell. `aspd guest` itself reads stdin and writes frames; it takes no guest-chosen paths or commands, which is good. Any flaw in the frame parser in `session` would run as the owner. The boundary relies on: sshd honoring the certificate force-command (true for stock OpenSSH), `PermitUserEnvironment no`, and no `AcceptEnv` for sensitive variables.
- Weak spots found: the kick is not sticky (H1), guest names can be forged (L2), certificates are not address-bound (L3), and `aspd` is found through the owner's PATH after the owner's shell start files run (the owner's own files, not the guest's).

---

## Test evidence

- Existing tests run and pass (see top). Existing tests relevant to claims: `TestDefaultDeny`, `TestHandleSingleUse`, `TestPendingCaps`, `TestSecretsNeverLeak`, `TestCertShape`, `TestGoogleDomain`, `TestGitHubOrgAndTeam`, `TestRevokedPersonReEntersOnlyIfStillAllowed`.
- One extra check, run from a temporary copy (`%TEMP%\apsis-review`, not in the repo, test file not kept): 40 simultaneous `Start` calls from one address against the fake provider. Result: 5 accepted, which equals the cap. So the per-address race (M4) was not reproduced with an instant provider.
- No other finding was run, because the useradd, sshd and PTY parts need a Linux server.

## Not checked

Linux behaviour of sshd with locked accounts (H1), the real race timing (H3), real GitHub and Google answers, and the mailer, dashboard and Shield (not in the tree).
