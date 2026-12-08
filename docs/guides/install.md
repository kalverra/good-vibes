---
id: install
title: Install
type: guide
summary: Install good-vibes with Homebrew, mise, go install, or a pinned project tool.
tags: [setup, install]
covers:
  - internal/upgrade
related: [getting-started]
---

# Install

good-vibes is one binary with no runtime dependencies. Pick the install path that matches how the project you work in
pins its tools.

## Before you start

You need one of:

- Homebrew, on macOS
- [mise](https://mise.jdx.dev), for a prebuilt binary or a source build
- a Go toolchain, for `go install`, the project `tool` directive, or a mise source build

## Steps

1. Install with Homebrew on macOS:

   ```sh
   brew trust kalverra/tap
   brew install kalverra/tap/good-vibes
   ```

   Homebrew treats a third-party tap as untrusted until you trust it. The cask comes from `kalverra/homebrew-tap` and
   points at the latest GitHub release.

2. Or install a prebuilt binary with mise:

   ```sh
   mise use -g github:kalverra/good-vibes
   ```

   The `github:` backend downloads the release archive for your OS and architecture, so it needs no Go toolchain. mise
   checks the archive against `checksums.txt` and against the GitHub build provenance attestation before it installs.

3. Or install with Go:

   ```sh
   go install github.com/kalverra/good-vibes/cmd/good-vibes@latest
   ```

4. Or pin it per project with Go's `tool` directive:

   ```sh
   go get -tool github.com/kalverra/good-vibes/cmd/good-vibes@latest
   go tool good-vibes --help
   ```

5. Or build from source with mise, which compiles the binary with your Go toolchain:

   <!-- good-vibes:unchecked a mise.toml, not good-vibes config -->

   ```toml
   [tools]
   "go:github.com/kalverra/good-vibes/cmd/good-vibes" = "latest"
   ```

6. Add the short `gv` alias if you want it:

   ```sh
   # bash / zsh
   echo 'alias gv=good-vibes' >> ~/.zshrc

   # fish
   echo 'alias gv good-vibes' >> ~/.config/fish/config.fish

   # or a shim on PATH
   ln -s "$(command -v good-vibes)" ~/.local/bin/gv
   ```

## Check your work

```sh
good-vibes --version
```

The version names the build you are running:

- A GoReleaser release prints its tag without the `v`, for example `0.3.0`.
- `go install ...@v0.3.0` prints the tag verbatim, `v0.3.0`.
- A build from a git checkout prints Go's pseudo-version, which carries the commit:
  `v0.3.1-0.20261201195411-bb781e028b5b`, with `+dirty` when the tree has changes. A checkout with no tags yet reports
  `v0.0.0-...`.
- `dev` means the build carries no version at all, such as a `go build -buildvcs=false` where Go cannot read the VCS.

Every release also ships `checksums.txt`, a keyless Cosign signature of it in `checksums.txt.sigstore.json`, and a
GitHub build provenance attestation for each archive and for `checksums.txt`. To verify a manual download, get the
archive you want plus `checksums.txt` and `checksums.txt.sigstore.json`, then run these commands in that directory:

```sh
# The archive was built by a run of release.yml in kalverra/good-vibes.
gh attestation verify "good-vibes_<version>_<os>_<arch>.tar.gz" --repo kalverra/good-vibes

# checksums.txt was signed by release.yml through GitHub's OIDC issuer.
cosign verify-blob \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp "^https://github\.com/kalverra/good-vibes/\.github/workflows/release\.yml@" \
  --certificate-oidc-issuer "https://token.actions.githubusercontent.com" \
  checksums.txt

# The archive matches the signed checksums.
shasum -a 256 -c checksums.txt --ignore-missing
```

`gh attestation verify` checks one file per call, so run it once for each archive you downloaded. The identity is a
regular expression because a release starts either from a tag push (`refs/tags/...`) or from `cut-release.yml`
(`refs/heads/main`).

## Upgrade

A clean release build checks for a newer release at most once a day, then prints one line to stderr after an eligible
command:

```text
good-vibes v0.5.0 is out (you have v0.4.2). Upgrade, then run good-vibes update in each repo.
```

The check runs in the background and the command waits at most 300ms for it, so a slow network never holds up your work.
The latest tag and the last attempt are cached in `good-vibes/upgrade.json` under the platform's user cache directory,
so a normal command stays offline. A failed fetch still records the attempt, so an offline machine tries once a day
rather than once per command.

The notice needs all of these:

- a clean release build, such as `0.5.0`; `dev`, pseudo-version, and `+dirty` builds never qualify
- stdout and stderr on a terminal
- no `CI` or `GITHUB_ACTIONS` variable

A piped command, a command that exits non-zero, `good-vibes --version`, and `good-vibes --help` print nothing. The line
shows once a day, and only when the latest release is newer than the running binary.

Turn it off in the project or user config:

```toml
upgrade_notice = false
```

Or for one shell session:

```sh
export GOOD_VIBES_UPGRADE_NOTICE=false
```

After upgrading, run `good-vibes update` in each repository so its managed skills and `AGENTS.md` block match the new
binary (see [update an existing repo](getting-started.md#update-an-existing-repo)).

## Next steps

Install user-level skill stubs once with `good-vibes skills install` so your agents can use the flow in any repository
(see [agent access](agent-access.md)), or walk through your first change in [getting started](getting-started.md).
