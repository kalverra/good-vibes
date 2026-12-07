# Task 2: Widen the Launchpad and drop duplicated pair details

## Done

- `viewLaunchpad` and `viewBoundary` now cap at `launchpadMaxWidth` (140 columns) instead of the 88-column prose
  width, so the header slug and full harness/model names fit on standard and wide terminals.
- Removed the fresh-run `Next up` raw task excerpt. Resumes still show it until Phase 2 replaces it with the phase
  schedule and resume stats.
- Removed the pair line's `build …` and `review …` duplication; the Worker and Reviewers rows already name those
  models. The pair line keeps the preset name, source badge, and ranking reason.
- Below `narrowLaunchpadWidth` (80 columns), the header drops ratings badges and the pair line drops its reason, leaving
  room for model names before anything is truncated.
- Added multi-width frame tests covering 130, 100, 72, and 70 columns, full model names, full slugs, header rule
  widths, the boundary picker, narrow metadata fallback, and the absence of fresh-run task previews.

## Deviations

The design said to remove the pair summary line entirely. I kept its name, source badge, and ranking reason because the
source badge and reason are not shown anywhere else; only the worker/reviewer duplication is gone. I also kept control
row notes such as `all 2 phases` at narrow widths because existing behavior and tests depend on them, and
`renderOptionRow` already drops those notes before shortening a model name.

## Open issues

- `Next up` still renders on resumed Launchpads. Phase 2 replaces it with the inline phase schedule and resume stats.
- `viewCustomizer` remains capped at `wideContentMaxWidth` (96); this task only relaxed the Launchpad and boundary
  picker.
- `contentMaxWidth` remains the 88-column default for other prose screens.

## Next-phase notes

- Use `launchpadMaxWidth` and `narrowLaunchpadWidth` from `internal/tui/styles.go` for the phase schedule so its
  columns follow the same widening and narrow fallback rules.
- Insert `renderLaunchpadPlan` where `viewLaunchpad` currently renders `renderNextUp`; fresh runs now have no task
  block, and resumes still pass through the `f.opts.resume != nil` branch.
- `TestRoleFormLaunchpadModelNamesAcrossWidths` and `TestRoleFormBoundaryUsesWideLaunchpadWidth` are the frame-test
  patterns to extend with schedule rows and resume telemetry.

## Commit

feat(tui): widen launchpad and trim header

The 88-column cap cut off the change slug and model names, while the header repeated the same models already shown on
the Worker and Reviewers rows. The start screen now uses the full reading width, drops secondary metadata only when it
does not fit, and leaves raw task previews to resumes.
