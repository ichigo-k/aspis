# Aspis — requirements.md

## Overview
Aspis is a CLI wrapper around SSH written in Go. Command: `asp`.
Fully backwards compatible: uses existing SSH keys, ~/.ssh/config and stock sshd.
Peer-to-peer only: no cloud or central server of any kind. Components:
- `asp` client (CLI)
- `aspd` server-side helper/daemon (single static Go binary)

## Principles
- Never invent crypto. Use golang.org/x/crypto/ssh, standard SSH certificates, TLS 1.3.
- sshd handles auth/encryption; aspd adds features on top over SSH.
- Default deny for all access.
- No central services: any third-party integration (OAuth, email) uses the
  server owner's own credentials, stored locally on that server only.
- Single static binary per component, embedded web assets.

## Phase 1 — Core
### Server management (writes ~/.ssh/config for the user)
- `asp add <name> <user@host>` / `asp ls` / `asp rm <name>`
- `asp <name>` connects

### Roaming + session resume
- Shell runs inside a persistent session kept by aspd (tmux-style).
- Survives laptop sleep, network change, disconnects.
- Client auto-reconnects and reattaches.
- v0.1 may use tmux under the hood; later replace with native Go session keeper (PTY via creack/pty).
- `asp new <server> <session>`, `asp attach <server> <session>`,
  `asp sessions <server>`, `asp detach`, `asp kill <server> <session>`

### File transfer (resumable, delta-based later)
- `asp push <local> <server>:<path>`
- `asp pull <server>:<path> <local>`
- `asp cp` scp-compatible syntax

### Port forwarding
- `asp fwd <server> <port>`

### Keys
- `asp keys` list/manage; `asp keys new --passkey` creates FIDO2 (sk-ed25519) key

## Phase 2 — Shared sessions (access to ONE live session only)
- `asp share <server> <session> [--read-only]` → one-time invite code
- `asp join <ip> <session> --code <code>`
- Invite issues a short-lived SSH certificate (default 30 min / single use),
  scoped ONLY to that session (no shell, no forwarding).
- `asp who`, `asp kick <session> <user>`, `asp unshare <session>` revoke instantly.
- Command attribution: show "<user> ran: <command>" in terminal and audit log.

## Phase 3 — Server access & identity (access to the WHOLE server)
Distinct from session sharing: invited people get their own login and own sessions.

### Roles
- `user`: own shell, no sudo
- `admin`: sudo, dashboard, Shield controls, can invite/revoke others
- Optional expiry on any grant: `--for 7d` (access auto-revoked when it ends)
- `asp members <server>` list people, role, method, expiry, last login
- `asp role <server> <member> user|admin`, `asp revoke <server> <member>`

### Invite methods
1. GitHub keys (no setup needed)
   - `asp invite <server> github:<username> --role user [--for 7d]`
   - Fetches github.com/<user>.keys
2. Bring-your-own SSO (owner configured)
   - `asp configure github|google` (or via dashboard) — owner supplies their own
     OAuth client ID/secret (stored only on that server, never shipped in binary).
   - `asp login <ip>` uses OAuth device flow → server issues short-lived (e.g. 12h) SSH cert.
   - Allow list, default deny:
     - `asp allow github:<user>`
     - `asp allow github-org:<org>[/<team>]`
     - `asp allow google:@<domain>`
   - Allow entries carry a role (default `user`).
3. Email / code invite (no GitHub or Google needed)
   - `asp invite <server> <email> --role user [--for 7d]`, or Invite button in dashboard.
   - Server generates a one-time invite code, emailed via owner's configured
     mail provider. If no email provider is configured, the code is shown to the
     owner to share manually (chat, etc.).
   - Invitee runs `asp accept <code>`:
     - Client generates an SSH key if none exists (passkey option offered).
     - Sends ONLY the public key to the server's enrollment endpoint.
   - Server validates code, adds key with role + expiry, invalidates code,
     and saves the server to the invitee's `asp ls` automatically.

### Enrollment endpoint (aspd)
- Small HTTPS endpoint whose only job is accepting invite codes + public keys.
- TLS 1.3 with aspd's own self-signed cert; the invite code bundles the server
  address and cert fingerprint, and the client pins it (no MITM, no CA needed).
- Invite codes: high-entropy, single use, default expiry 48h, bound to the
  invited email/role. Stored hashed.
- Rate limited and protected by Shield (auto-block on repeated bad codes).
- Owner can disable the endpoint entirely or set it to only run while invites are pending.
- Every enrollment written to the activity log and triggers an alert.

## Phase 4 — Dashboard
- Served by aspd on localhost ONLY. Never bind to public interfaces.
- `asp dash <server>` tunnels over SSH and opens browser.
- Pages:
  - Overview (CPU/mem/disk/uptime)
  - Sessions (kick)
  - Shared sessions (revoke)
  - Members: list, role change, revoke, pending invites (resend/cancel), Invite button
  - Activity log (logins, failures, shares, enrollments, attributed commands)
  - Keys/certs (remove)
  - Blocked IPs (block/unblock), failed-login chart
  - Alerts feed
  - Settings: SSO providers, email/notification config, Shield thresholds,
    enrollment endpoint on/off

## Phase 5 — Shield (server security)
aspd does not handle auth itself; it reads sshd logs (journald or /var/log/auth.log)
and drives the system firewall (nftables, with iptables fallback).

### Brute-force protection
- Watch failed SSH logins and failed invite-code attempts; after N failures in
  T minutes (configurable, e.g. 5 in 10 min) auto-block the IP for a set duration
  (escalating on repeat).
- Never block IPs on the allow list or the current admin's session IP.

### Block / allow lists
- `asp block <server> <ip|cidr> [--for 24h]`, `asp unblock <server> <ip>`
- `asp blocked <server>` lists blocked IPs with reason and expiry
- `asp allow-ip <server> <ip|cidr>` — optional strict mode: only listed IPs may connect
- Optional country allow/deny via local GeoIP database (no external calls)

### Alerts
- Trigger on: login from a new IP, root login, burst of failed attempts,
  new key added, new member enrolled, role changed to admin
- Delivery channels (all optional, owner-configured in dashboard Settings):
  - Terminal notice on next `asp` connect (always on)
  - Email via owner's own provider (see Email providers)
  - Webhook (owner's URL)
- "Send test alert" button in Settings
- No Aspis-run email or notification service exists.

### Email providers
Used for alerts and invites. Owner picks one in dashboard Settings and supplies
their own credentials. Implement behind a common `Mailer` interface.
- API-based:
  - Resend (API key)
  - SendGrid (API key)
  - Mailgun (API key + domain + region US/EU)
  - Postmark (server token)
  - Amazon SES (access key, secret, region)
  - Brevo, formerly Sendinblue (API key)
- SMTP (generic: host, port, username, password, TLS/STARTTLS), with presets:
  - Gmail (address + app password)
  - Outlook / Microsoft 365
  - Zoho Mail
  - Custom / self-hosted SMTP
- Common fields: from address, from name, recipient list.

### Security audit
- `asp audit <server>` checks sshd_config and system for:
  password auth enabled, root login allowed, weak/old key types,
  keys with no expiry in shared contexts, open dashboard binding,
  enrollment endpoint left open with no pending invites, expired members not removed
- Prints findings with severity and a suggested fix; `--fix` applies safe fixes
  after confirmation (always keep a backup of sshd_config)

## Secrets storage
- All credentials (OAuth secrets, email API keys, SMTP passwords) stored locally
  on the server, encrypted at rest, file readable only by the aspd user (0600).
- Invite codes stored hashed.
- Secrets are write-only in the dashboard (show masked, allow replace/delete).
- Never logged, never included in audit output.

## Non-goals (for now)
- NAT traversal / relays
- Custom crypto or custom transport
- Any hosted/cloud component, including email or notification relays

## Tech
- Go, golang.org/x/crypto/ssh, creack/pty, embedded web UI (embed package)
- crypto/tls for enrollment endpoint (self-signed, fingerprint pinning)
- nftables/iptables integration, local GeoIP database
- Mailer interface: provider HTTP APIs + net/smtp (or a maintained SMTP lib)
- Structured JSON audit logs
- Tests for: reconnect/resume, cert expiry/scope, allow-list enforcement,
  role permissions, invite code single-use/expiry, fingerprint pinning,
  auto-block thresholds and never-block-admin safety, secret masking,
  each mailer provider (mocked HTTP/SMTP)
