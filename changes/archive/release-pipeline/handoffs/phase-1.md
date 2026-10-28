# Phase 1 handoff

## Done

- `.goreleaser.yaml` builds `./cmd/good-vibes` for darwin and linux on amd64 and arm64 with `CGO_ENABLED=0`, stamps `main.version`, names archives `good-vibes_<version>_<os>_<arch>`, writes `checksums.txt`, filters changelog noise, and publishes a Homebrew cask to `kalverra/homebrew-tap`.
- `cli.New` sets `root.Version`, so `good-vibes --version` prints the stamped build. A test covers it.
- `goreleaser build --snapshot --clean` builds all four targets. The snapshot binary prints `good-vibes version 0.0.0-SNAPSHOT-none`.

## Deviations

- Used `homebrew_casks` rather than `brews`: goreleaser deprecated formula generation in v2.10.
- `goreleaser check` needs a remote for its `scm` validation. It was run with a temporary `origin` that was removed afterward.

## Open issues

- The cask hook uses the `install` form supported by goreleaser 2.18; 2.19 deprecates it in favor of `install_steps`.

## Files touched

- `.goreleaser.yaml` (new)
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`

## Next-phase notes

- The workflow passes `HOMEBREW_TAP_GITHUB_TOKEN` to the cask publisher.
- Run `goreleaser check` only with a remote present.
