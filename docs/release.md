# How to release Aspis

One tag makes two packages: `asp` (the client) and `aspd` (the server).
GitHub Actions builds both for Linux, Mac and Windows (amd64 and arm64).

## One-time setup (owner does this once)

The source repo `ichigo-k/aspis` stays private. Downloads live in public repos, so installs work without a login:

- `ichigo-k/aspis-releases` holds the release files and the install scripts.
- `ichigo-k/homebrew-tap` holds the Homebrew formulas.
- `ichigo-k/scoop-bucket` holds the Scoop manifests.

These three repos already exist. What is left:

1. **Make one token.** On GitHub go to Settings, Developer settings, Personal access tokens, Fine-grained tokens. Give it access to only the three public repos above, with "Contents: Read and write".
2. **Save it as one secret** in the private `aspis` repo: Settings, Secrets and variables, Actions, "New repository secret". Name it `RELEASES_TOKEN`. It publishes the release files and updates the Homebrew and Scoop repos.

   Never paste a token in a file or a chat.

## Each release

```
git checkout main
git pull
git tag v0.1.0
git push origin v0.1.0
```

The tag must start with `v`. The workflow `release` first runs the whole `ci` workflow (see below). If any check fails, nothing is released. Then it runs GoReleaser. When it is green, the Releases page has the downloads and the checksum file, and the tap and bucket have new files.

Check it: open the Actions tab and watch the run.

## How people install

| What | Mac / Linux | Windows |
| --- | --- | --- |
| Client `asp` | `curl -fsSL https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.sh \| sh` | `irm https://github.com/ichigo-k/aspis-releases/releases/latest/download/install.ps1 \| iex` |
| Server `aspd` | add `-s -- --server` after `sh` | add `-Server` (see top of `install.ps1`) |
| Homebrew | `brew install ichigo-k/tap/asp` or `.../aspd` | |
| Scoop | | `scoop bucket add ichigo-k https://github.com/ichigo-k/scoop-bucket` then `scoop install asp` |

The scripts never use sudo. They install to `/usr/local/bin` if you can write there, else `~/.local/bin`. On Windows they install to `%LOCALAPPDATA%\Programs\aspis`.

## Update alert

`asp` looks for a newer release at most once a day and prints one line on stderr. It stays quiet when output is not a terminal, when the version is `dev`, or when `ASPIS_NO_UPDATE_CHECK=1`. `asp update` shows the right upgrade command for how it was installed. `aspd version` shows the same notice. Nothing replaces itself.

## If a release fails

- Tap or bucket step fails with 401/403: the token is wrong or lacks write access. Fix the secret, then delete the tag (`git push origin :refs/tags/v0.1.0`, `git tag -d v0.1.0`) and tag again.
- Test step fails: fix the code, then re-tag as above.

## Tests that guard releases

The `ci` workflow (`.github/workflows/ci.yml`) runs on every pull request and every push to a branch. `release.yml` runs the same file before it releases.

| Check | What it catches |
| --- | --- |
| gofmt, `go vet`, `go test` on Ubuntu, macOS and Windows | Bugs on one system only. This is where the Linux and Mac terminal tests run. |
| Builds for linux, darwin, windows, each amd64 and arm64 | Code that does not compile somewhere. |
| `goreleaser build --snapshot` | A broken `.goreleaser.yaml`, or a build that no longer makes both `asp` and `aspd`. |
| `shellcheck install.sh` and a parse of `install.ps1` | Mistakes in the install scripts. |
| `internal/release/install_test.go` (inside `go test`) | `install.sh` picks the right file for each OS and CPU, refuses unknown ones, refuses a bad checksum and installs nothing, and honours `--server` and `--both`. It uses a fake release folder and a fake `uname`. It skips if `sh` or `curl` is missing. |
| `internal/update/update_test.go` and `internal/cli/update_test.go` | Update alert: newer, same, older, bad JSON, slow server, cache under 24 hours, opt-out variable, no notice when output is not a terminal. |

To make a failed check block merging: Settings, Branches, add a rule for `main`, tick "Require status checks to pass", and pick the `ci` checks.

To run the install test by hand on a Mac or Linux box: `go test ./internal/release`.