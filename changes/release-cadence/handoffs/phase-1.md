# Phase 1: Phase 1: Check the release config on every PR

## Done

### Task 1: Add `.github/workflows/release-check.yml` that runs `goreleaser check` and…

- Added `.github/workflows/release-check.yml`, which runs `goreleaser check` and
  `goreleaser build --snapshot --clean` on every pull request and every push to `main`, with no path filter.
- Added `covers` entries for `.goreleaser.yaml` and `.github/workflows` to the release runbook.
- Updated the release runbook's step 1 to say CI runs the config check and snapshot build before a merge.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- The Phase 2 CI gate should poll workflow file `release-check.yml`. Its only job is named `goreleaser`, but the gate
  reads runs by workflow file, so the file name is the stable handle.
- The checkout requests full history and tags. That is not strictly needed for a snapshot build, but it keeps the
  check close to the release job's repository view.

## Files touched

- `.github/workflows/release-check.yml`
- `docs/decisions/changes/human-led-planning.md`
- `docs/runbooks/release.md`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 300ms, markdown changed: docs/decisions/changes/human-led-planning.md, actionlint 100ms, docs 200ms; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files)
- Rounds used: 1 of 3; verify failures: 0
