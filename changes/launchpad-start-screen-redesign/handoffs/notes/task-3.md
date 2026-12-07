# Task 3: Show the phase and final-gate schedule inline

## Done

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

## Deviations

The design leaves resume duration, spend, and run totals to Task 4. This task adds resume status markers (`✓`, `▸`, `○`)
and the docs-pass badge now because they come from the same renderer; completed-phase duration, cost, and run totals stay
for Task 4. The phase title column strips a leading `Phase N:` so the schedule does not repeat the number column. A
resume's docs pass is passed through `ResumeInfo.DocsPass`; the design did not name that field, but without it the final
row would claim no docs review on a resumed run.

## Open issues

- `renderNextUp` still renders on resumed Launchpads. Task 4 replaces it with a concise resume-at line and run totals.
- `launchpadPlanBudget` reserves a fixed 13 lines for the header, controls, and footer. An unusually tall header (many
  pair warnings) can still push the footer on a very short terminal.
- Folding keeps the first rows and the final gate. On a resume that stops late, the active phase can be hidden behind
  the `+N more` line until Task 4 folds completed phases first.

## Next-phase notes

- Add `ResumeInfo.View *runview.View` and read completed phases, task counts, duration, and spend in `launchpadPlanRows`.
  Replace the fresh ratings cell with the result line for completed phases, and show run totals above the schedule.
- Remove the `renderNextUp` call from `viewLaunchpad` when adding the resume-at and totals lines.
- `TestRoleFormLaunchpadPlanMarksResumePosition` is the pattern for resume frame tests; `launchpadPlanWidthsFor` already
  sizes the meta column, so a `✓ 2/2 · 18m · $0.62` result fits the same cell.

## Commit

feat(tui): add inline launchpad phase schedule

The start screen hid which phases review inline and which models run at each gate behind the Phase Customizer. The
Launchpad now shows the whole schedule inline, keeps the final gate row visible when a long plan folds, and marks resume
progress.
