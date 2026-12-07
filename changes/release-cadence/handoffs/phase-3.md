# Phase 3: Phase 3: Write `min_version` from init

## Done

### Task 5: Add `config.ReleaseVersion`, pass its minor floor as `templates.Data.MinVersion` from…

- Added `config.ReleaseVersion`, which accepts only a clean canonical `vX.Y.Z` tag, and `config.ReleaseFloor`, which
  turns a release into the minor floor `X.Y.0`.
- `init` now writes `min_version = "<floor>"` on a release build and leaves the commented example on a dev or
  pseudo-version build. `templates.Data` carries the value as `MinVersion`.
- Reworded `RequireVersion`'s error to name `good-vibes.toml` and the upgrade-then-`update` fix.
- Updated the config reference and the getting-started guide to say init sets the floor, and dropped the "once `init`
  writes it" qualifier from the release runbook.
- Kept uninstall able to recognize both the new config and the commented starter an earlier init wrote.

### Phase review fix

- Added a `gosec` suppression to the `writeFile` test helper in `internal/cli/uninstall_test.go`, matching the existing
  `appendFile` helper. `good-vibes verify lint` now passes with 0 issues.
- The uninstall fix from the previous round is unchanged: only the config spec in `planConfigFiles` normalizes the
  generated `min_version` line, so `managedFileItem` stays generic.
- The version and hand-raised-floor subtests still pin the config match, and `go test ./internal/cli/ -run TestUninstall`
  passes.

## Deviations

### Task 5

- The design names `ReleaseVersion` only. I added `ReleaseFloor` beside it so the semver math and the "is this a release"
  rule stay in `config`, instead of making `cli` import `golang.org/x/mod/semver`.
- `ReleaseVersion` also requires the canonical `vX.Y.Z` form, so shorthand tags such as `v1.2` do not count as a clean
  release. That matches the full-tag rule `tools/nexttag` already uses.
- `uninstall` compares the project config against both the current floor and the old commented form, so upgrading and
  then uninstalling an untouched starter still removes it.

## Open issues

### Task 5

- None for this task. The pre-existing `docs/reference/commands.md` drift recorded in Task 4 remains; this task does not
  touch it.

## Next-phase notes

### Task 5

- Phase 4's upgrade notice should call `config.ReleaseVersion` for its "real release build" rule rather than adding a
  second semver check.
- `docs/reference/config.md` is generated from `internal/config/defaults.toml`. Edit the comment beside the key or the
  Pinning prose there, then run `good-vibes docs generate config`.
- Init writes the floor from `cli.App.Version`, so a test harness with a release version sees `min_version`, while its
  default `"dev"` version can be used to pin the commented path.

### Phase review fix

- The config match ignores only the generated `min_version` line, whether commented or active. Any other edit to
  `good-vibes.toml` still asks before removal.

## Files touched

- `docs/guides/getting-started.md`
- `docs/reference/config.md`
- `docs/runbooks/release.md`
- `internal/cli/cli_test.go`
- `internal/cli/init.go`
- `internal/cli/uninstall.go`
- `internal/cli/uninstall_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/templates/files/config.toml`
- `internal/templates/templates.go`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, phase-3-review-2, phase-3-review-3
- Verify: verify passed: gv-fix reused, lint reused, markdown reused, test 12.8s, test-runs 1m49.3s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 3 of 3; verify failures: 1
