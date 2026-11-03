# Phase 2 handoff: Pick the team count on the start screen

## Done

- `tui.Selection` and `tui.StyleChoice` carry `Teams`. `PickOptions` gained `Teams` for the initial value.
- `startChoices` fills each choice from its config or profile: the single-session entry, the plain orchestrated entry,
  and every named profile. `defaultSelection` carries the config count when the start screen is skipped.
- `chooseResume` seeds the selection and the resume preview with the saved count. An explicit `--teams` on the resume
  overrides it, and otherwise an older run without a saved count falls back to config.
- `runOrchestrated` passes the selection's count as `Options.Teams`. The flag value remains the fallback when a
  selection has no count, and the flag layer still makes `--teams` beat files, env, and profiles.
- The start screen and resume preview show `· N teams` only when the run is orchestrated and the brief includes a phase
  in a parallel group. The control stays hidden for a single session and for a design without a group.
- `+` and `=` raise the count, `-` lowers it. The range is `1` through the widest group still ahead, computed from
  `Brief.Phases`. The help line adds `+/- teams` only when the control shows.
- The roster marks grouped phases with their group, such as `p4 Panel  ∥ panel`.
- `changeStyle` loads the selected style's or profile's count and clamps it to the same range.
- A finished picker returns the count in `Selection.Teams`; a single session returns zero.
- TUI tests cover hidden controls, the `+`/`-`/`=` range and header/help updates, grouped roster rows, style-change
  loading, and the resume preview returning a changed count.
- CLI tests cover `--teams` seeding the start-screen options and every style, and a resume preview count reaching
  `Options.Teams` and being saved with the run.
- Updated the picking-agents and parallel-groups text in `docs/concepts/orchestrated-runs.md`.

## Deviations

- The design's resume wording lists saved, config, then the flag. The resume preview uses explicit flag, then saved,
  then config, because `--teams` is the documented way to choose a different count on a resume and must seed and win
  over the saved value.
- The initial count is clamped to the widest group as well as the keys. A config or saved value above the widest group
  would otherwise show a number the control cannot return to and that starts no extra lanes.
- `changeStyle` replaces a hand-changed count with the new style's count, as designed and as roles already behave.
- No design approach or risk changed.

## Open issues

- None blocking. The per-phase picker and dashboard picker still omit the count by design; it is set only at start and
  resume.
- A resume in the middle of a group sees only the phases still ahead in `Brief.Phases`, so its upper bound is the group
  width that remains, not necessarily the group's original size. This matches "the widest group still ahead".
- `TestImplementResumePreviewTeamsReachesOptions` uses the same setup-stop point as the Phase 1 resume test. If resume
  setup changes, keep a way for a CLI test to observe the saved count after the preview returns.

## Files touched

- `internal/tui/preview.go`
- `internal/tui/picker.go`
- `internal/tui/form.go`
- `internal/tui/tui_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `docs/concepts/orchestrated-runs.md`

## Next-phase notes

- This was the last phase. The change is ready for close-out.
- Close-out can cite the final behavior: `--teams`, the start-screen and resume-preview control, the saved count, and
  the parallel-groups documentation.
- Verification run for this phase: `go test ./internal/tui/ ./internal/cli/ ./internal/orchestrate/`,
  `golangci-lint run ./internal/tui/... ./internal/cli/...`, and `good-vibes docs lint`, all passing.

## Run log

- Mode:
- Checkpoints: task-3
- Verify: passed
- Rounds used: 1 of 2
