# Phase 4: dashboard

Look: option B "Nightwatch" (`docs/mockups/phase4/b-nightwatch.html`). Tailwind (CDN), Alpine.js and Lucide icons, no build step.

## Use

    asp dash <server> [--port N] [--no-open]

asp asks aspd for a one-time link, opens an SSH tunnel to the dashboard on the server's 127.0.0.1:7480, and opens the browser. Ctrl-C closes it.

## How it is kept safe

- aspd listens on 127.0.0.1 only and refuses any other address (`internal/dash/dash.go`).
- `dash.open` is an RPC like any other: admins and owners only. The token works once, for 2 minutes.
- The token becomes a session cookie (HttpOnly, SameSite=Strict, 12 hours). Every change needs POST, a CSRF header and a same-origin Origin.
- A Host that is not localhost is refused (stops DNS rebinding).
- Every action goes through the normal RPC permission checks, as the person who ran `asp dash`. A removed or demoted admin is out at their next click.
- An admin cannot end or change an owner's sessions.
- Server data is shown with `x-text` only, never as HTML. Headers: CSP, no framing, no referrer, no caching.

## Pages

Overview, Alerts, Sessions, Shared sessions, Members (role, remove, invite, cancel invite, unban), Keys & certificates, Blocked IPs (block, unblock), Activity log (filters), Settings (GitHub/Google sign-in, allow rules, Shield limits, sign-up port on/off).

## New server calls

`dash.open`, `dash.overview`, `dash.sessions`, `dash.kick`, `dash.unshare`, `dash.end_session`, `dash.activity`, `dash.alerts`, `dash.blocked`, `dash.block`, `dash.unblock`, `dash.keys`, `dash.settings`, `dash.shield_limits`, `dash.enroll`, `members.invites`, `members.cancel_invite`.

Config: `<state>/dash.json` with `port` and `disabled`.

## Limits

- The browser loads Tailwind, Alpine, Lucide and fonts from the internet. A server whose admin has no internet sees an unstyled page. Fix later: copy the files into `internal/dash/web`.
- Alpine needs `'unsafe-eval'` in the CSP.
- CPU, memory, disk and uptime are read on Linux only; macOS and Windows servers show "—".
- Blocked IPs are the sign-up port blocks. Firewall blocks for SSH come with Shield (Phase 5).
- Email setup and invite resend need the mailer (Phase 5).
- Turning the sign-up port on or off takes effect after aspd restarts.
- Not run on a real Linux server yet. Checked: go test, vet, builds for linux, darwin and windows, and screenshots of the pages with sample data on Windows.
