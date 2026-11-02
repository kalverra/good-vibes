# Phase 3 handoff

## Done

- Added `orchestrate.AllModeNames` so the start screen lists presets and custom modes.
- Added the `App.Preview` seam and the start path in `internal/cli`: inspect the plan, build the styles, show the
  screen, then branch to one session or an orchestrated run.
- Removed the separate starting picker from `runOrchestrated`; the start screen now supplies the mode and lineup.
- A selected harness model is passed to the single-session request.
- `--print`, `--no-pick`, non-terminal starts, and resume keep their current paths.
- Added CLI tests with a fake preview and internal tests for the style and flag mapping.
- Updated the implement, orchestrated-run, command, config, and Herdr docs.

## Deviations

- Added `defaultSelection` so `--no-pick` and non-terminal starts resolve only the chosen style. Without it, a broken
  custom mode would block a single-session start.
- Updated `docs/reference/config.md` and `docs/guides/herdr.md` in addition to the three docs named in the design,
  because both described the old starting picker.
- The single-session style carries `MaxRounds: 1` to satisfy role validation. The screen does not show it and the single
  path ignores it.
- `--worker`, `--reviewer`, `--no-reviewers`, and `--ui` remove the single-session option, so the screen cannot offer a
  choice those flags contradict.
- `printPrompt` still looks up the adapter before printing, keeping the old `--harness` validation under `--print`.

## Open issues

- Resume does not show the start screen. It continues the saved run, and the per-phase picker remains where its agents
  change. This follows the design.
- The start screen resolves every available mode. A broken custom mode now fails the screen with that mode's error.
  `--no-pick`, `--print`, and non-terminal starts are unaffected.

## Files touched

- `internal/cli/implement.go`
- `internal/cli/cli.go`
- `internal/cli/implement_test.go`
- `internal/cli/implement_internal_test.go`
- `internal/orchestrate/mode.go`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/guides/herdr.md`

## Next-phase notes

The change is ready to close. The manual check is `mise run test:implement`; press `q` to cancel the preview or `s` to
start. The E2E Go test runs without a TTY, so it still exercises the old non-terminal path.
