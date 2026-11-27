# Phase 3: sign-in (SSO) server side

Not committed. Go module `aspis`, built on a Windows dev PC (no Linux).

## What was built

| Part | File |
|---|---|
| Config, allow rules, RPC methods, component | `internal/sso/sso.go` |
| Login flow: start, poll, allow match, cert | `internal/sso/login.go` |
| Provider interface, HTTP helper, device flow | `internal/sso/provider.go` |
| GitHub and Google providers | `internal/sso/github.go`, `internal/sso/google.go` |
| Blank import so aspd loads it | `cmd/aspd/sso.go` |
| Find or create a sign-in member | `internal/members/sso.go` (`Service.EnsureSSO`) |

### RPC (contract unchanged)
- `sso.configure` (settings): client ID goes to `<state>/sso.json`; the secret only to `d.Secrets` under `sso.<provider>.client_secret`. Audit event `settings` with provider only.
- `sso.status` (settings): `{providers:[{provider, configured}]}`. Configured means client ID and secret both stored.
- `allow.add`, `allow.remove`, `allow.list` (members). Strict regex per kind. `admin` only for the Owner. An admin cannot change or remove an admin rule. Rules are stored lowercase. Max 200 rules.

### Enrollment endpoint kinds
- `login.start {provider}`: forbidden if not configured. Starts the provider device flow. GitHub scope is `read:user`, plus `read:org` only if an org rule exists. Google scopes are `openid email profile`. Returns `{handle, user_code, verification_uri, interval, expires_in}`. The handle is 128 random bits, kept in memory, life at most 15 min, at most 50 pending, at most 5 per IP. The `device_code` stays in memory.
- `login.poll {handle, pubkey}`: `{status:"pending"}` or `{status:"ok", cert, user, role, expires, host_key, server}`.
  - A poll before the interval passes is answered `pending` without calling the provider. `slow_down` adds 5 s.
  - Once the person finishes, the handle is spent. Allow or deny, it never works again.
  - Default deny: no matching rule gives `forbidden`, an audit `login_failed`, `RecordFailure(ip)`.
  - Highest matching role wins. GitHub org/team rules call the API only when such a rule exists (`/user/memberships/orgs/<org>` must be `active`, plus the team endpoint for team rules). Google needs `email_verified` and `hd` equal to the rule domain, and the email must end in that domain.
  - Member: found by identity (`github:<login>` or `google:<email>`), else created with no login keys (`sso:github` / `sso:google`).
  - Cert: principal = member name, 12 h (shorter if the member's grant ends sooner), PTY only, no forwarding, agent, X11 or user-rc. KeyID `sso:<provider>:<login or email>`.
  - Audit `login`; alert `member_enrolled` for new members, `role_admin` for new admins.
  - Only plain public keys are accepted: certificates and multi-line input are refused.

### Provider HTTP
https only (a test flag allows http), 10 s timeout, 1 MB body cap, redirects not followed. Errors are fixed text: they never include URLs, bodies or secrets. Provider error codes are shown only if they match `^[a-z_]{1,40}$`.

### Changes in `internal/members`
- New `EnsureSSO` (`sso.go`). An existing member keeps their role. An ended grant is refused, never revived.
- `unixAccounts.Ensure` now accepts an empty key list and writes an empty `authorized_keys`. Needed because sign-in members use certificates. The old "no keys" refusal was not covered by a test. Other callers always pass keys.

## Revoked and expired people
Revoked people are not members, so a revoked person re-enters only if an allow rule still matches. Then a **new** member is created. The old unix account stays locked, so the new name may get a number (`alice2`). An expired member still in the file (before the sweep) is refused with "your access has ended". Removing an allow rule does not remove people who already joined; use `asp revoke`.

## Tests (`go test -count=1 -v ./internal/sso`)
All pass. Names:
`TestParseRule`, `TestDefaultDeny`, `TestDeniedHandleIsDead`, `TestGitHubUserRule`, `TestGitHubOrgAndTeam`, `TestNoOrgScopeWithoutOrgRule`, `TestGoogleDomain` (unverified, no hd, other domain, lookalike), `TestAdminViaAllowOnlyByOwner`, `TestHandleExpiry`, `TestHandleSingleUse`, `TestPendingCaps`, `TestStartRefusedWhenNotConfigured`, `TestSlowDownAndInterval`, `TestProviderDeniedOrExpired`, `TestPubkeyMustBePlainKey`, `TestCertShape`, `TestExpiredMemberNotRevived`, `TestRevokedPersonReEntersOnlyIfStillAllowed`, `TestSecretsNeverLeak`, `TestConfiguredStatus`, `TestRPCPermissions`, `TestGitHubProviderHTTP`, `TestGoogleProviderHTTP`, `TestProviderCallLimits`. Members: `TestEnsureSSO`.

`TestSecretsNeverLeak` scans every RPC reply, error, audit line and alert for the device code, client secret and access token.

## Command output
```
gofmt -l internal cmd          (no output)
go vet ./...                   (no output)
go test -count=1 ./...         all packages ok, including internal/sso and internal/members
GOOS=linux  go build ./cmd/... exit 0
GOOS=darwin go build ./cmd/... exit 0
GOOS=windows go build ./cmd/... exit 0
```

## Limits
- Pending sign-ins live in memory: an aspd restart ends them (the person runs `asp login` again).
- The per-IP limit counts pending sign-ins from one address; the enrollment endpoint adds its own rate limit.
- The real GitHub and Google calls were never run (no network, no OAuth app). Tested against fake servers that copy their documented answers.
- A GitHub 403 on a membership check (for example rate limit) counts as "not a member" (fails closed).
- The cert is signed for `sshd` to accept through the CA; `sshd` must trust the CA and the member's account must exist. That setup is outside this item. The Linux account creation (`useradd`) was not run here.
- A person's role comes from the first match; later rule changes do not change an existing member (use `asp role`).
- Google: only `hd` hosted domains match domain rules, so personal Gmail accounts cannot match them.
