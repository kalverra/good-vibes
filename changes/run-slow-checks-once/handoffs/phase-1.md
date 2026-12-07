# Phase 1: Phase 1: Nudge the next worker about hand runs

## Done

### Task 1: Nudge a worker that ran a configured check by hand: add `matchHandRun` with exact and…

- Added `HandRun` and `Cursor.HandRuns` (`hand_runs`), plus exact and family matching in `matchHandRun`. A command equal to a check's full run counts at any duration; a family match needs the 60s floor. The longest family wins, configured `quick` forms are skipped, and extra flags such as `-count=1` are recorded.
- A worker turn saves its hand runs on the lane cursor, and the task, gate-fix, phase fix, integration, and final worker prompts render `## Checks you ran by hand` from one writer. The field is cleared when the prompt is built and the clear rides with the next step save.
- Added tests for matching, grouping, final-only marking, extra-flag detection, and the prompt section, and documented the nudge in `docs/concepts/orchestrated-runs.md`. The generated run-state reference now lists `hand_runs`.

## Deviations

None.

## Open issues

### Task 1

A custom `implement.prompts.final_worker` template gets the nudge only when it includes `{{.HandRunsText}}`; the other worker prompts are built in Go and always carry it.

## Next-phase notes

### Task 1

Phase 2 changes the final gate's cache behavior only. It needs no hand-run state beyond the new `hand_runs` cursor field.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/herdr/herdr-dynamic-agent-panes.md`
- `docs/decisions/review/default-review-standards.md`
- `docs/reference/run-state.md`
- `internal/orchestrate/commands.go`
- `internal/orchestrate/commands_internal_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/prompts/final-worker.md`
- `internal/orchestrate/prompts/integration.md`
- `internal/orchestrate/state.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 300ms, lint 4.7s, markdown reused, changed: docs/decisions/herdr/herdr-dynamic-agent-panes.md, docs/decisions/review/default-review-standards.md, test 1m31.7s, test-runs 1m44.3s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
