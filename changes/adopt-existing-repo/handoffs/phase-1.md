# Phase 1: Phase 1: Leave starter docs unguarded until the first fill

## Done

### Task 1: Add `templates.HighLevelStarter` and move `TitleFromSlug` into `templates`; make `init` render high-level docs through it; add `docs.IsStarter` and have `docs.GuardOnDisk` skip a doc whose `before` is absent or matches its rendered starter ignoring whitespace, with docs, check, and final gate tests for every guard case in Verification. Update the guard text in `docs/reference/change-files.md` and the high-level docs section of `docs/reference/config.md`, and add the glossary term `Starter doc`.

- Added `templates.HighLevelStarter` and moved `TitleFromSlug` into `templates`; `init` and `uninstall` render high-level starters through the shared helper.
- Added `docs.IsStarter`, which treats an absent file or a whitespace-only difference from the rendered starter as a starter.
- `docs.GuardOnDisk` now skips a doc with a missing or still-starter `before` copy, and returns a render error instead of silently passing a bad template.
- Added docs, check, and final-gate tests for first fill, CRLF/reflow, missing-at-HEAD, committed-fill edits, deletion, and no-template guards.
- Updated the guard text in `docs/reference/change-files.md` and `docs/reference/config.md`, and added the `Starter doc` glossary term.

## Deviations

None.

## Open issues

### Task 1

- A starter rendered by an older binary that no longer matches the current template stays guarded, as the design anticipated.
- A partial first fill is committed as filled; the `gv-adopt` skill in a later phase is the mitigation.

## Next-phase notes

### Task 1

Phase 2 can build on the same docs/check load path. No new sentinel or printer changes were made here.

## Files touched

- `GLOSSARY.md`
- `docs/decisions/agents/uninstall.md`
- `docs/decisions/orchestration/personal-checks.md`
- `docs/reference/change-files.md`
- `docs/reference/config.md`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/docs_cmds.go`
- `internal/cli/init.go`
- `internal/cli/uninstall.go`
- `internal/docs/highlevel.go`
- `internal/docs/highlevel_test.go`
- `internal/orchestrate/run_test.go`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 500ms, lint 3.4s, markdown changed: docs/decisions/agents/uninstall.md, docs/decisions/orchestration/personal-checks.md, test 1m22.5s, test-runs 1m30.9s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
