---
id: install
title: Install
type: guide
summary: Install good-vibes with Homebrew, go install, or a pinned project tool.
tags: [setup, install]
related: [getting-started]
sources: [".goreleaser.yaml", "cmd/good-vibes/main.go"]
last_verified: 2026-11-05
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

   ```toml
   [tools]
   "go:github.com/kalverra/good-vibes/cmd/good-vibes" = "latest"
   ```

5. Add the short alias if you want it:

   ```sh
   echo 'alias gv=good-vibes' >> ~/.zshrc
   ```

## Check your work

```sh
good-vibes --version
```

A released build prints its tag, for example `good-vibes version 0.3.0`. A `go build` from a checkout prints `dev`.

Downloads also ship with `checksums.txt`. To verify a manual download:

```sh
shasum -a 256 -c checksums.txt --ignore-missing
```
