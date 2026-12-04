---
id: install
title: Install
type: guide
summary: Install good-vibes with Homebrew, go install, or a pinned project tool.
tags: [setup, install]
related: [getting-started]
---

# Install

good-vibes is one binary with no runtime dependencies. Pick the install path that matches how the project you work in
pins its tools.

## Before you start

You need one of:

- Homebrew, on macOS
- a Go toolchain, for `go install` or the project `tool` directive
- [mise](https://mise.jdx.dev), if you already manage tools that way

## Steps

1. Install with Homebrew on macOS:

   ```sh
   brew install kalverra/tap/good-vibes
   ```

   The cask comes from `kalverra/homebrew-tap` and points at the latest GitHub release.

2. Or install with Go:

   ```sh
   go install github.com/kalverra/good-vibes/cmd/good-vibes@latest
   ```

3. Or pin it per project with Go's `tool` directive:

   ```sh
   go get -tool github.com/kalverra/good-vibes/cmd/good-vibes@latest
   go tool good-vibes --help
   ```

4. Or pin it in `mise.toml`:

   <!-- good-vibes:unchecked a mise.toml, not good-vibes config -->

   ```toml
   [tools]
   "go:github.com/kalverra/good-vibes/cmd/good-vibes" = "latest"
   ```

5. Add the short `gv` alias if you want it:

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

Downloads also ship with `checksums.txt`. To verify a manual download:

```sh
shasum -a 256 -c checksums.txt --ignore-missing
```

## Next steps

Install user-level skill stubs once with `good-vibes skills install` so your agents can use the flow in any repository
(see [agent access](agent-access.md)), or walk through your first change in [getting started](getting-started.md).
