# Phase 2: Phase 2: Inline phase schedule and resume progress stats

## Done

### Task 3: Add `renderLaunchpadPlan` in `internal/tui/form.go` showing every phase's worker model…

- Added `renderLaunchpadPlan` to `internal/tui/form.go`. It draws one aligned row per phase with the phase title, ratings
  and task progress, the resolved worker model, and the review timing (`final gate`, `per phase · <model>`,
  `per task · <model>`, or `no review`).
- Added an explicit `FG Final gate` row with its worker, reviewers, and `docs` when the docs pass runs. A resumed run
  reads whether the docs pass runs from the new `ResumeInfo.DocsPass` field.
- The schedule resolves empty phase lineups through the same pair/style fallback as the controls, so a Pair preset shows
  its real worker and reviewers on every row.
- Long plans cap to the terminal height and fold behind `+N more (press p for all)`, keeping the final gate row visible.
- Added frame tests for the three phase review timings, the final gate row, full model names at 130/100/72 columns, plan
  folding at a short height, and resume status markers. Updated `docs/reference/config.md` with the inline schedule.

### Task 4: Pass `runview.View` through `tui.ResumeInfo` in `internal/cli/implement.go`, render…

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

### Phase review fix

- `launchpadPhaseMeta` now reads a saved phase's result only when its state is not `runview.PhaseQueued`, so a queued
  phase keeps its `c:/r:` ratings and planned task count on resume.
- Added a queued-phase assertion to `TestRoleFormResumeLaunchpadShowsProgress` and rewrote the matching resume sentence
  in `docs/concepts/implement-sessions.md`.
- Both fold tests now assert the rendered frame fits the window height and keeps `esc cancel`, and a new
  `TestRoleFormLaunchpadPlanFoldsResumeWithPairAndStop` covers a resume whose pair and stop reason add reserved lines.
- Named every Launchpad height reserve (`launchpadChromeLines`, `pairHeaderLines`, `checksSourceLines`,
  `resumeProgressLines`, `mixedRosterLines`, `errorLines`, `discoveryLines`) with comments on what each covers.
- Reworded the `finalDocsPass` comment to say `ResumeInfo` carries the config the resumed run will execute with.

## Deviations

### Task 3

The design leaves resume duration, spend, and run totals to Task 4. This task adds resume status markers (`✓`, `▸`, `○`)
and the docs-pass badge now because they come from the same renderer; completed-phase duration, cost, and run totals stay
for Task 4. The phase title column strips a leading `Phase N:` so the schedule does not repeat the number column. A
resume's docs pass is passed through `ResumeInfo.DocsPass`; the design did not name that field, but without it the final
row would claim no docs review on a resumed run.

### Task 4

- The design named `runview.Load` / `runview.Build`; only `Load` exists, so the CLI uses `Load`.
- The launchpad header no longer repeats the run id, position, and stop reason. The body's `Resume at` line is the single
  concise resume line the design asks for; the Phase Customizer still shows the header `Resume` and `Stopped` lines.
- "Active time" and phase durations use a compact whole-minute form (`42m`, `18m`) instead of the dashboard's `42m0s`.

## Open issues

### Task 3

- `renderNextUp` still renders on resumed Launchpads. Task 4 replaces it with a concise resume-at line and run totals.
- `launchpadPlanBudget` reserves a fixed 13 lines for the header, controls, and footer. An unusually tall header (many
  pair warnings) can still push the footer on a very short terminal.
- Folding keeps the first rows and the final gate. On a resume that stops late, the active phase can be hidden behind
  the `+N more` line until Task 4 folds completed phases first.

### Task 4

- `launchpadPlanBudget` still reserves a fixed 13 lines for chrome. A very tall header (many pair warnings) can push the
  footer on a short terminal.
- A resumed schedule whose saved run view cannot be read falls back to cursor-based markers and shows no phase durations
  or spend; only run task counts come from the brief.

## Next-phase notes

### Task 3

- Add `ResumeInfo.View *runview.View` and read completed phases, task counts, duration, and spend in `launchpadPlanRows`.
  Replace the fresh ratings cell with the result line for completed phases, and show run totals above the schedule.
- Remove the `renderNextUp` call from `viewLaunchpad` when adding the resume-at and totals lines.
- `TestRoleFormLaunchpadPlanMarksResumePosition` is the pattern for resume frame tests; `launchpadPlanWidthsFor` already
  sizes the meta column, so a `✓ 2/2 · 18m · $0.62` result fits the same cell.

### Task 4

- This is the last task in the change. The resume and fold helpers (`renderResumeProgress`, `completedPhaseCount`,
  `foldResumeLaunchpadPlan`) are the places to extend if later work adds more run telemetry to the start screen.
- `TestRoleFormResumeLaunchpadShowsProgress` covers per-phase and run totals; `TestRoleFormLaunchpadPlanFoldsFinishedResumePhases`
  covers folding finished phases; `TestImplementResumePreview` asserts the CLI populates `ResumeInfo.View`.

### Phase review fix

- `launchpadPlanBudget` now reads named reserves, so a new header or footer line only needs one constant and comment.
- The fold tests assert `strings.Count(view, "\n")+1 <= height`; extend that check when a new screen line is added.

## Files touched

- `docs/concepts/implement-sessions.md`
- `docs/reference/config.md`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/tui/form.go`
- `internal/tui/preview.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2
- Verify: verify passed: gv-fix reused, lint reused, markdown reused, test reused, test-runs reused, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 2 of 2; verify failures: 0
