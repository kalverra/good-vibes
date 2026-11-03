# Phase 1 handoff: Save and pass the team count

## Done

- `orchestrate.RunSettings` now saves `teams` (omitted when zero). `settingsFromConfig` fills it, and `applyRunSettings`
  restores it only when above zero so runs created before this change keep reading config.
- `orchestrate.Options` gained `Teams int`. A new run applies it before `claimRun`, so the first saved run state carries
  it. A resume applies it after the saved settings and updates `run.Settings.Teams` for the next resume.
- Orchestrate tests cover a new run with three lanes at once and a saved count, a resume using the saved count over
  config, a resume overriding the saved count, and an old run without a saved count reading config.
- `implement` gained `--teams N`. It rejects values below `1`, maps into the `implement.teams` flag layer, implies an
  orchestrated run, is refused with `--style session`, and is accepted on resume while the other run-setting flags stay
  refused. `runOrchestrated` passes it as `Options.Teams`.
- `implement --print` reports `teams: N (groups: base, panel)` when the design has a parallel group and reports the
  saved count on a resume plan.
- CLI tests cover the flag layer, group and no-group print output, zero teams, session style, resume acceptance, resume
  printing, and `--teams` reaching `Options.Teams` on a resume.
- Updated `docs/reference/commands.md`, the `implement.teams` text in `docs/reference/config.md`, and the parallel
  groups section of `docs/concepts/orchestrated-runs.md`.

## Deviations

- The design says `runOrchestrated` always passes the selection's team count as `Options.Teams`. That field does not
  exist until Phase 2, so Phase 1 passes `flags.teams` directly. Phase 2 should make the selection the single source and
  keep the flag as the value that seeds it.
- A resume plan prints `run.Settings.Teams`, but falls back to config when an older run has no saved count. This keeps
  the printed plan useful for runs created before this change.
- No design approach or risk changed. The remaining gap is intentional staging, not a wrong design.

## Open issues

- The start screen and resume preview do not show or change the team count yet. Phase 2 owns `Selection.Teams`,
  `StyleChoice.Teams`, `PickOptions.Teams`, the `+`/`-` control, and the roster group marker.
- Until Phase 2, a start screen selection has no team count; `runOrchestrated` uses the flag value and otherwise lets
  config and saved settings decide.
- `TestImplementResumeTeamsReachesOptions` forces setup to stop after settings are applied. If resume setup changes,
  keep a way for a CLI test to observe the saved team count.

## Files touched

- `internal/orchestrate/state.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/cli/implement_internal_test.go`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/concepts/orchestrated-runs.md`

## Next-phase notes

- Add `Teams` to `Selection` and `StyleChoice`, filled by `startChoices` from each config or profile. Add it to
  `PickOptions` for the initial value.
- Fill the resume selection from `run.Settings.Teams`, then config, then `--teams` when given. The no-pick and
  no-terminal paths must carry the same value.
- Replace the flag-only `Options.Teams` path with `selection.Teams`. Keep the flag layer entry so `--teams` still beats
  files, env, and profiles, and still seeds a skipped start screen.
- Show the control only for an orchestrated run whose brief includes a parallel group. Limit it to `1` through the
  widest group ahead, update the header and help line, mark grouped roster rows, and load a style's count in
  `changeStyle`.
- Update the start screen text in `docs/concepts/orchestrated-runs.md` and add TUI plus CLI coverage from the design's
  verification list.

## Run log

- Mode:
- Checkpoints: task-1, task-2
- Verify: passed
- Rounds used: 1 of 2
