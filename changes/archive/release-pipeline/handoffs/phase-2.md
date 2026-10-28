# Phase 2 handoff

## Done

- `.github/workflows/release.yml` runs goreleaser on a `v*` tag with `contents: write`, full history, and both tokens.
- `actionlint` passes. The actions are on their current majors (`checkout@v7`, `setup-go@v7`, `goreleaser-action@v7`), because the older majors still run on the deprecated node20 runtime.
- `docs/guides/install.md` covers Homebrew, `go install`, the Go `tool` directive, mise, the alias, version checks, and checksums.
- `docs/runbooks/release.md` covers preconditions (remote, tap secret, tap repo), the tag flow, rollback, and verification.
- README install section now leads with Homebrew and links the install guide.
- `docs/reference/commands.md` documents `--version`, and `docs/guides/getting-started.md` links the install guide.

## Deviations

- Used `homebrew_casks` instead of the deprecated `brews` section. Goreleaser deprecated formula generation in v2.10 and recommends casks. The design was updated.
- The cask has a post-install hook that strips the macOS quarantine flag, since the binaries are unsigned.
- The cask has no `test` stanza; casks do not support one. The `--version` flag is still added and tested.
- `goreleaser check` needs a remote to validate the `scm` section. I added `origin` temporarily, ran the check, and removed it. The config validated. Publishing remains unverified.

## Open issues

- The repository still has no remote and no `HOMEBREW_TAP_GITHUB_TOKEN`. The first tagged release is the real test.
- No code signing or notarization. Homebrew strips quarantine; direct downloads may need `xattr -d com.apple.quarantine`.
- The workflow does not run tests before publishing. The expectation is that the tag points at a commit that passed the pre-push hook.

## Files touched

- `.goreleaser.yaml` (new)
- `.github/workflows/release.yml` (new)
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `docs/guides/install.md` (new)
- `docs/runbooks/release.md` (new)
- `docs/guides/getting-started.md`
- `docs/reference/commands.md`
- `docs/llms.txt`
- `README.md`

## Next-phase notes

- Phase 3 is the close-out. Run `goreleaser check` with a temporary remote if you need to re-validate, then remove it before committing.
- The first real release should be `v0.3.0`, matching the milestone.
