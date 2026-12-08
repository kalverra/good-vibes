# Phase 1: Phase 1: Switch cut-release to a daily schedule with auto-computed bump

## Done

### Task 1: Update `.github/workflows/cut-release.yml` to run daily at 14:00 UTC (`0 14 * * *`)…

- Changed `cut-release.yml` to run daily at 14:00 UTC (`0 14 * * *`).
- Added `auto` as the `workflow_dispatch` bump option and default, keeping `patch` and `minor` as explicit overrides.
- Added a `Resolve bump` step that maps the requested mode to `patch` or `minor`: `auto` takes `minor` when
  `good-vibes release notes --to HEAD` contains `## Breaking changes`, an explicit `patch` fails on the same range, and
  both skip the notes before the first `v*` tag.
- Fed the resolved bump to `tools/nexttag` and kept the existing no-op exit for a `HEAD` that already carries the tag.
- Changed the scheduled CI-gate skip summary to `"Skipped today."` and removed the old `Refuse a breaking patch` step,
  whose guard now lives in `Resolve bump`.

### Task 2: Update `docs/runbooks/release.md` and `AGENTS.md` to document the daily schedule…

- Rewrote `docs/runbooks/release.md` for the daily 14:00 UTC schedule, including the bump-resolution step that takes
  `minor` on a breaking range and `patch` otherwise.
- Documented `auto` as the dispatch default, with `patch` and `minor` as explicit overrides and the explicit `patch`
  guard against shipping a breaking change.
- Updated the breaking-change section, the daily CI-gate skip wording, and the stalled-schedule check from ~8 days to
  ~2 days with a `bump=auto` recovery dispatch.
- Replaced the `AGENTS.md` rule so a breaking change bumps the next scheduled or dispatched release to `minor`
  automatically.
- Regenerated `docs/llms.txt` after changing the runbook summary.

## Deviations

### Task 1

- Quoted `resolved="patch"` because shellcheck (through `actionlint`) reads a bare `patch` as a command reference
  (SC2209), since `patch` is also an executable.

## Open issues

### Task 1

- `tools/nexttag` still refuses `major`, so a breaking change caps at a `minor` bump, as before.

### Task 2

- `docs/decisions/release/release-cadence.md` still describes the weekly patch schedule. It is a prior ADR and stays as
  history; the close-out for this change should record the new daily cadence.
- The daily schedule and bump resolution have not run live; only `actionlint` and dry-run dispatch after merge can
  confirm them.

## Next-phase notes

### Task 1

- Task 2 updates `docs/runbooks/release.md` and `AGENTS.md`; the runbook still describes the weekly patch schedule and
  the removed `Refuse a breaking patch` step.

### Task 2

- Phase 1 is complete after this task. Close-out should capture the daily schedule, the `auto` default, and the
  automatic `minor` bump in the change ADR.
- Run `gh workflow run cut-release.yml --field dry_run=true` after merge to confirm `auto` resolves the expected bump.

## Files touched

- `.github/workflows/cut-release.yml`
- `AGENTS.md`
- `docs/decisions/release/release-signing.md`
- `docs/llms.txt`
- `docs/runbooks/release.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 400ms, markdown reused, changed: docs/runbooks/release.md, docs reused; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
