## Done

- Added `ResumeInfo.View *runview.View` and load it in `chooseResume`, so the resume preview carries the saved run's
  phases, task counts, usage, and spend. A failed read leaves `View` nil and the screen still opens.
- Added `Resume at` and `Progress` lines above the schedule on resumed Launchpads. The resume line names the phase, task,
  and round or the final-gate stage and stop reason; the progress line shows spend, active time, and task counts.
- Finished schedule rows now show task progress, duration, and spend, and their markers come from the loaded run's phase
  states instead of the saved cursor. The final gate marker follows the gate's saved state.
- Long resumed plans fold finished phases first behind `↑ N earlier phases`, keeping the active phase and final gate
  visible; fresh plans keep the existing `+N more` folding.
- Updated `docs/concepts/implement-sessions.md` and `docs/reference/config.md`, and added TUI resume-progress, fold, and
  CLI `ResumeInfo.View` tests.

## Deviations

- The design named `runview.Load` / `runview.Build`; only `Load` exists, so the CLI uses `Load`.
- The launchpad header no longer repeats the run id, position, and stop reason. The body's `Resume at` line is the single
  concise resume line the design asks for; the Phase Customizer still shows the header `Resume` and `Stopped` lines.
- "Active time" and phase durations use a compact whole-minute form (`42m`, `18m`) instead of the dashboard's `42m0s`.

## Open issues

- `launchpadPlanBudget` still reserves a fixed 13 lines for chrome. A very tall header (many pair warnings) can push the
  footer on a short terminal.
- A resumed schedule whose saved run view cannot be read falls back to cursor-based markers and shows no phase durations
  or spend; only run task counts come from the brief.

## Next-phase notes

- This is the last task in the change. The resume and fold helpers (`renderResumeProgress`, `completedPhaseCount`,
  `foldResumeLaunchpadPlan`) are the places to extend if later work adds more run telemetry to the start screen.
- `TestRoleFormResumeLaunchpadShowsProgress` covers per-phase and run totals; `TestRoleFormLaunchpadPlanFoldsFinishedResumePhases`
  covers folding finished phases; `TestImplementResumePreview` asserts the CLI populates `ResumeInfo.View`.

## Commit

feat(tui): show resume progress on launchpad

A resumed start screen only marked phases and repeated the raw next task, so it hid what the run had finished and spent.
Loading the run view into `ResumeInfo` lets the Launchpad show completion, duration, cost, run totals, and the resume
point, and fold finished phases so the phase being continued stays visible.
