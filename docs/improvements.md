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
