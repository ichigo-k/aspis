# Improvements to make

Found while testing v0.1.0 on a real Ubuntu server.

## 1. aspd must run as a background service

Today `aspd serve` runs in the foreground and holds the terminal. If the terminal closes, aspd stops. A server tool must start on its own and keep running.

What to build:
- A command that sets it up in one step, for example `sudo aspd install-service`. It writes a systemd unit (`/etc/systemd/system/aspd.service`), runs `systemctl enable --now aspd`, and creates the state and socket folders with the right owner.
- `aspd uninstall-service` to undo it.
- Restart on crash (`Restart=on-failure`) and start at boot.
- `install.sh --server` could offer this at the end, but must still never run sudo by itself. It should print the one command to run.
- Mac (launchd) later.

## 2. aspd fails with a bare "permission denied" as a normal user

`aspd serve` as a normal user stops with `mkdir /var/lib/aspd: permission denied`. It should say what to do: run it as root, or set `ASPD_STATE` and `ASPD_SOCKET` to folders you own.

## 3. sudo cannot find aspd after the script install

The script installs to `~/.local/bin`, which `sudo` does not search, so `sudo aspd serve` says "command not found". Fix: for `--server`, prefer `/usr/local/bin` when the user can use sudo, or print the `sudo cp` line the user needs.

## 4. Help pages should feel like normal Linux commands

`aspd help` prints one short usage block. Make both `asp` and `aspd` behave like standard tools:
- `--help` and `-h` work on the main command and on every subcommand (`aspd session --help`).
- Each help page is detailed, with: name and one-line purpose, usage line, a description, every flag with its short and long form and default, examples, exit codes, and "see also".
- Real flags on every command (`--server`, `--port`, `--json`, `--quiet`, `--verbose`, `--version`), written the same way everywhere.
- Unknown flags print a clear error and the usage line, then exit 2.
- Optional later: man pages (`man asp`) and shell completion for bash, zsh, fish and PowerShell.

## 5. Found in the first real test (v0.1.0)

Worked: `add`, `ls`, `rm`, connect, `push`, `pull`, `cp`, `fwd`, `new`.

Problems:
- `asp dash` fails: `aspd: open /var/lib/aspd/config.json: permission denied`. `aspd rpc` runs as the user and cannot read root's config. Fixed locally on branch `fix-sshd-principals` (commit 14fb6f5), not released.
- `aspd setup-sshd --apply` wrote a quoted program path; sshd refused it ("must be an absolute path"). Fixed locally (fded331), not released.
- `asp new` drops you into the shell with no hint. It should print one line first: "Session work. Ctrl-b then d to leave it running."
- Typing `exit` inside a session ends it for good. Fine, but the start hint should say so.
- `asp sessions` prints nothing when there are none. It should say "No sessions on my-cloud-pc."
- `asp detach` only prints the key hint. Either remove it from the list or make it detach from inside a session.
- Pasting several `asp` lines at once: after `asp new` attaches, the rest go to the server shell ("Command 'asp' not found"). Not a bug, but worth a note in the docs.
- BUG: `asp sessions my-cloud-pc` printed nothing, but `asp new my-cloud-pc work` then said session "work" already exists. The list hides real sessions.
- The "already exists" hint says `asp attach <server> work`; it should name the real server: `asp attach my-cloud-pc work`.
- `asp share` fails with the same `config.json: permission denied` as `asp dash` (same fix, 14fb6f5).

## 6. Leave a session by typing a command

Users want to type a command to leave a session running, not remember Ctrl-b d.
- Add `aspd detach`: typed inside a session (it runs on the server), it tells aspd to drop this connection and keep the session alive. aspd knows which session from an env var it sets in the session (e.g. `ASPD_SESSION`).
- Keep Ctrl-b d as the fast way; it also works inside vim or a running program, where a typed command cannot.
- `asp new` / `asp attach` print one start line: "Session work. Type `aspd detach` (or Ctrl-b d) to leave it running. `exit` ends it."
- Decided: `aspd detach` only. No `aspd --exit` (sounds like stopping aspd), no `/exit` (the shell reads it as a file path), no extra alias.

## 7. Speed

Measured on this PC: `aspd version` and `asp ls` start in about 15 ms once warm. The first run of a new binary took 3 to 9 s, which is Windows Defender scanning it, not aspd.

So the slow part is likely the network: every `asp` command opens a new SSH connection (Ghana to San Francisco, several round trips for the handshake and login). To confirm on the user's PC: `time ssh my-cloud-pc true` vs `time asp sessions my-cloud-pc`. If they are close, SSH is the cost.

Fix ideas, in order:
- Reuse one SSH connection: `asp` passes `-o ControlMaster=auto -o ControlPath=... -o ControlPersist=10m`. Later commands skip the handshake (about 1 round trip instead of many). Works with Linux, Mac and MSYS2 ssh; Windows' built-in OpenSSH does not support it, so detect and skip there.
- If `aspd` itself is slow on the server, profile `aspd rpc` (startup, config load) there.
