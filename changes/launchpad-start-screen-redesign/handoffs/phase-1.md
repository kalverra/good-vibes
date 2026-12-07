# Phase 1: Phase 1: Fix Launchpad role resolution and widen start screen layout

## Done

### Task 1: Fix `loadRun`, `launchpadRoles`, and `launchpadReviewerValue` in `internal/tui/form.go`…

- Reworked `loadRun`, `launchpadRoles`, `launchpadReviewerValue`, and
  `launchpadReviewerMeta` in `internal/tui/form.go` to resolve the effective run lineup instead of trusting Phase 1's
  raw entry. An empty phase worker or reviewer list now falls back to the run's pair, the selected style, or the final
  gate, so a Pair preset never shows `none`/`no review` and a mixed-cadence run names the reviewers later phases use.
- Added `resolveLineup`, `resolveRoles`, `effectiveRunRoles`, and `fillPairGaps`. `fillPairGaps` writes the pair's
  worker and reviewers into partial phase entries so the committed `Selection` matches what the Launchpad shows and
  still validates.
- Added `TestRoleFormPairPresetShowsResolvedRoles`, `TestRoleFormMixedCadenceNamesLaterPhaseReviewers`, and
  `TestRoleFormPairPresetKeepsResolvedSelection` in `internal/tui/tui_test.go`, covering pair selection, mixed cadences,
  and `Selection` output through a customizer round-trip.

### Task 2: Relax `viewLaunchpad` and `viewBoundary` width caps (up to 140 columns with graceful…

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

### Phase review fix

- Rewrote the Launchpad sentences in `docs/reference/config.md` and `docs/concepts/implement-sessions.md`: `Next up` is
  resume-only, the pair line carries the name/source/reason instead of repeating models, the screen widens to 140
  columns, and below 80 columns it drops ratings and the pair reason before shortening names.
- Reverted the unrelated prose reflows in `docs/decisions/orchestration/cache-friendly-prompts.md`,
  `docs/decisions/tui/tui-redesign.md`, and `docs/reference/run-state.md`.
- Replaced the three copies of the pair-fill rule with one `fillPair` helper that both `resolveLineup` and `resolveRoles`
  call, and made `fillPairGaps` build `next` from `resolveLineup` before writing it back.
- Added tests for the style-worker fallback in `resolveLineup`/`resolveRoles`, the final-gate reviewer fallback in
  `launchpadReviewerValue`/`launchpadReviewerMeta` (`final gate only`), and `fillPairGaps` after `changeStyle` with a
  partial roster, asserting both row text and `Selection`.

## Deviations

### Task 1

The design described display-only resolution helpers. I also repair the draft roster (`fillPairGaps`) because a phase
entry with no worker would otherwise either fail `Draft.Result` validation or be silently normalized to the catalog's
first harness, making `Selection` contradict the resolved rows. `resolveLineup` fills from the pair before that
normalization runs.

### Task 2

The design said to remove the pair summary line entirely. I kept its name, source badge, and ranking reason because the
source badge and reason are not shown anywhere else; only the worker/reviewer duplication is gone. I also kept control
row notes such as `all 2 phases` at narrow widths because existing behavior and tests depend on them, and
`renderOptionRow` already drops those notes before shortening a model name.

### Phase review fix

None. The design's pair semantics are unchanged; only the duplication the reviewer named moved into one helper.

## Open issues

### Task 1

- The 88-column `contentMaxWidth` clamp and the fresh-run `Next up` block are untouched; both belong to Task 2.
- The pair summary line still repeats the worker/reviewer models shown on the resolved rows; Task 2 removes that
  duplication.
- `effectiveRunRoles` picks the first non-empty reviewer list across phases. When phases truly use different reviewer
  lists it shows the first plus an override count rather than every list; the inline schedule in Task 2 will show each
  phase's own reviewers.

### Task 2

- `Next up` still renders on resumed Launchpads. Phase 2 replaces it with the inline phase schedule and resume stats.
- `viewCustomizer` remains capped at `wideContentMaxWidth` (96); this task only relaxed the Launchpad and boundary
  picker.
- `contentMaxWidth` remains the 88-column default for other prose screens.

### Phase review fix

- The style fallback fills the display only. A saved phase with an empty worker and no pair still fails `Roles.Validate`
  on submit, which is pre-existing behavior and outside this phase's scope.

## Next-phase notes

### Task 1

- `effectiveRunRoles`, `resolveLineup`, and `pairRecord` are ready to feed the Task 2 `renderLaunchpadPlan` rows without
  re-reading Phase 1.
- `fillPairGaps` runs after draft construction and on every style change. If Task 2 adds phase-schedule rows that read
  `f.roster`, they will see the repaired pair lineups.
- `ResumeInfo.View` is still absent; Task 2 adds it for completed-phase telemetry.

### Task 2

- Use `launchpadMaxWidth` and `narrowLaunchpadWidth` from `internal/tui/styles.go` for the phase schedule so its
  columns follow the same widening and narrow fallback rules.
- Insert `renderLaunchpadPlan` where `viewLaunchpad` currently renders `renderNextUp`; fresh runs now have no task
  block, and resumes still pass through the `f.opts.resume != nil` branch.
- `TestRoleFormLaunchpadModelNamesAcrossWidths` and `TestRoleFormBoundaryUsesWideLaunchpadWidth` are the frame-test
  patterns to extend with schedule rows and resume telemetry.

### Phase review fix

- `launchpadMaxWidth` and `narrowLaunchpadWidth` in `internal/tui/styles.go` are the width contract the phase schedule
  should reuse.
- `EffectiveRunRoles` resolves across phases, so the schedule can read the same worker/reviewer values without a second
  resolution path.

## Files touched

- `docs/concepts/implement-sessions.md`
- `docs/decisions/orchestration/cache-friendly-prompts.md`
- `docs/decisions/tui/tui-redesign.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/tui/form.go`
- `internal/tui/styles.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix 400ms, lint changed: internal/tui/form.go, markdown changed: docs/decisions/orchestration/cache-friendly-prompts.md, docs/decisions/tui/tui-redesign.md, docs/reference/run-state.md, test 19.4s, tidy 0s, docs 2s; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 2 of 2; verify failures: 0
