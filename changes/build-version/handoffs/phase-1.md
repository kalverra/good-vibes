# Phase 1: Phase 1: Resolve the version from build info

## Done

### Task 1: Add `resolveVersion` in `cmd/good-vibes/main.go` with the ldflags, module version, VCS revision, `dev` order, call it once in `main` for both `cli.App.Version` and `fang.WithVersion`, and table-test every branch in `cmd/good-vibes/main_test.go`. Add the pseudo-version and `dev-<hash>` cases to the `RequireVersion` table test in `internal/config/config_test.go`.

- Added `resolveVersion(stamped, info, ok)` in `cmd/good-vibes/main.go`. The ldflags value wins; otherwise it reads
  `Main.Version`, then the 12-char `vcs.revision` as `dev-<hash>` (with `-dirty` when `vcs.modified` is true), then
  `dev`.
- `main` calls `debug.ReadBuildInfo` once and passes the resolved string to both `cli.App.Version` and
  `fang.WithVersion`.
- Table test `TestResolveVersion` in `cmd/good-vibes/main_test.go` covers every branch in the design's verification
  list: ldflags, unreadable build info, tag, pseudo-version, `+dirty`, `(devel)` with and without a revision, a short
  revision, a modified tree, and an empty `Main.Version`.
- Added `RequireVersion` cases in `internal/config/config_test.go`: a pseudo-version above the minimum passes, a
  `dev-<hash>` value is skipped, and a pseudo-version with an older base fails.

### Task 2: Drop `-ldflags` from the `install:local` task in `mise.toml` so local installs carry Go's pseudo-version, and update `docs/guides/install.md` ("Check your work": `go install @tag` prints the tag, a checkout build prints a pseudo-version with its commit, `dev` only without VCS), `docs/reference/commands.md` (`--version` line), and the Pinning section of `docs/reference/config.md` (which builds the guard skips and that local builds are now checked), and add a `go install ...@<tag>` check to the verify list in `docs/runbooks/release.md`.

- Dropped `-ldflags` from the `install:local` task in `mise.toml`, so `mise run install:local` takes Go's own version
  stamp. Verified with a temp `GOBIN`: `go install ./cmd/good-vibes` reports
  `v0.0.0-20261204022022-4884d2d6bb74+dirty`.
- Rewrote "Check your work" in `docs/guides/install.md` to name what each path prints: a GoReleaser tag without `v`, the
  `go install @<tag>` tag verbatim, a checkout pseudo-version with its commit and `+dirty`, and `dev` only when Go
  cannot stamp a version.
- Updated the `--version` line in `docs/reference/commands.md` to describe the resolved version instead of the release
  stamp.
- Expanded the Pinning section of `docs/reference/config.md` to say that local builds are checked and that `dev` and
  `dev-<hash>` are skipped because they are not valid semver.
- Added a `go install ...@<tag>` check to the Verify list in `docs/runbooks/release.md`, and corrected the stale
  `RequireVersion` comment in `internal/config/config.go` that said local builds are unversioned.

## Deviations

### Task 2

- `docs lint` enforces per-doc line budgets, and both reference docs grew past theirs. Raised `commands.md` from 777 to
  782 and `config.md` from 930 to 936, and added the new content to each `budget.reason`.

## Open issues

### Task 1

- A checkout build now reports a pseudo-version (or `dev-<hash>`) instead of `dev`, so a repo pinning `min_version`
  above the checkout will refuse to run. This is the intended guard, but the docs task in phase 2 must say so.

### Task 2

- The release runbook's `go install ...@<tag>` check needs a published tag, so it runs only after the first release.

## Next-phase notes

### Task 1

- Phase 2 still needs the `mise.toml` `-ldflags` removal and the docs updates (`docs/guides/install.md`,
  `docs/reference/commands.md`, `docs/reference/config.md`, `docs/runbooks/release.md`).
- Verified locally: a plain `go build` prints `v0.0.0-20261204022022-4884d2d6bb74+dirty`, and
  `go build -buildvcs=false` prints `dev`.

### Task 2

- Both phase 1 tasks are done. No later phase is listed in the design.
- The only unverified design check left is the post-tag `go install github.com/kalverra/good-vibes/cmd/good-vibes@<tag>`
  run, which belongs to the release runbook.

## Files touched

- `cmd/good-vibes/main.go`
- `cmd/good-vibes/main_test.go`
- `docs/decisions/orchestration/fast-tests.md`
- `docs/guides/install.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/runbooks/release.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `mise.toml`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 300ms, lint 9.2s, markdown 0s, test 3.6s, tidy 0s, docs 200ms; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
