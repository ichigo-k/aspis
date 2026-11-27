# How to release Aspis

One tag makes two packages: `asp` (the client) and `aspd` (the server).
GitHub Actions builds both for Linux, Mac and Windows (amd64 and arm64).

## One-time setup (owner does this once)

1. **Make the repo public.** Open `ichigo-k/aspis` on GitHub, go to Settings, then Danger Zone, then "Change visibility". The install scripts and the update check cannot download from a private repo.
2. **Create two empty public repos** on your account `ichigo-k`:
   - `homebrew-tap` (holds the Mac/Linux Homebrew formulas)
   - `scoop-bucket` (holds the Windows Scoop manifests)

   Add a README to each so they are not empty.
3. **Make two tokens.** On GitHub go to Settings, Developer settings, Personal access tokens, Fine-grained tokens.
   - Token one: access to only `homebrew-tap`, permission "Contents: Read and write".
   - Token two: access to only `scoop-bucket`, permission "Contents: Read and write".
4. **Save them as secrets** in the `aspis` repo: Settings, Secrets and variables, Actions, "New repository secret".
   - Name `HOMEBREW_TAP_TOKEN`, value token one.
   - Name `SCOOP_BUCKET_TOKEN`, value token two.

   Never paste a token in a file or a chat.
5. **Check the Actions permission.** Settings, Actions, General, "Workflow permissions": pick "Read and write permissions".

## Each release

```
git checkout main
git pull
git tag v0.1.0
git push origin v0.1.0
```

The tag must start with `v`. The workflow `Release` runs the tests, then GoReleaser. When it is green, the Releases page has the downloads and the checksum file, and the tap and bucket have new files.

Check it: open the Actions tab and watch the run.

## How people install

| What | Mac / Linux | Windows |
| --- | --- | --- |
| Client `asp` | `curl -fsSL https://raw.githubusercontent.com/ichigo-k/aspis/main/install.sh \| sh` | `irm https://raw.githubusercontent.com/ichigo-k/aspis/main/install.ps1 \| iex` |
| Server `aspd` | add `-s -- --server` after `sh` | add `-Server` (see top of `install.ps1`) |
| Homebrew | `brew install ichigo-k/tap/asp` or `.../aspd` | |
| Scoop | | `scoop bucket add ichigo-k https://github.com/ichigo-k/scoop-bucket` then `scoop install asp` |

The scripts never use sudo. They install to `/usr/local/bin` if you can write there, else `~/.local/bin`. On Windows they install to `%LOCALAPPDATA%\Programs\aspis`.

## Update alert

`asp` looks for a newer release at most once a day and prints one line on stderr. It stays quiet when output is not a terminal, when the version is `dev`, or when `ASPIS_NO_UPDATE_CHECK=1`. `asp update` shows the right upgrade command for how it was installed. `aspd version` shows the same notice. Nothing replaces itself.

## If a release fails

- Tap or bucket step fails with 401/403: the token is wrong or lacks write access. Fix the secret, then delete the tag (`git push origin :refs/tags/v0.1.0`, `git tag -d v0.1.0`) and tag again.
- Test step fails: fix the code, then re-tag as above.
