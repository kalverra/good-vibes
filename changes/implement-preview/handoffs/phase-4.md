# Phase 4 handoff

## Done

- Added `ResumeInfo` to the start screen. It shows the run id, phase, task, round, and stop reason before the plan.
- A resume fixes the run's mode, so the style row has no arrows, and the action key says `resume`.
- Added `Brief.Focus` so the plan shows the run's saved phase and task even when an earlier task is unticked.
- Added `chooseResume`: loads the newest or named run, uses its mode and saved lineup, inspects the worktree, falls back
  to the main tree when the worktree's change folder is gone, and opens the screen unless `--no-pick`, `--print`, or no
  terminal applies.
- `orchestrate.Start` now honors `opts.Roles` on resume. An unchanged lineup keeps the saved round budget and pending
  conversations; a changed lineup adopts the mode's budget and clears the worker/reviewer sessions.
- Added tests for the resume screen, `Brief.Focus`, the CLI resume path (preview, cancel, `--no-pick`, missing run), and
  the resume lineup logic.
- Updated the implement, orchestrated-run, command, config, and Herdr docs.

## Deviations

- `sameAgents` compares worker and reviewers without `MaxRounds`. A resume with the same agents but a changed config
  budget keeps the saved budget and conversations; only an agent change starts fresh. Comparing whole `Roles` would have
  discarded a pending turn on a config change.
- The worktree fallback uses the main change store only when the worktree's change folder is missing. A present but
  invalid worktree still fails with its own error.
- `--harness` applies on resume only when the run has no saved roles. A saved lineup wins, and the screen is where it
  changes.

## Open issues

- If the worktree is gone, the preview reads the main tree and the run may still rebuild the worktree on start. The
  start validates again, so a stale main tree cannot start stale work silently.
- A resume preview resolves only the run's mode, not every configured mode, so a broken custom mode cannot block a
  resume.

## Files touched

- `internal/tui/preview.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/tui_test.go`
- `internal/implement/implement.go`
- `internal/implement/implement_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/run_test.go`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/guides/herdr.md`

## Next-phase notes

The change is ready to close. `mise run test:implement` exercises the new-run screen; the resume screen needs a stopped
run, so use an existing run and `good-vibes implement <slug> --resume`.
