# Task 1: Resolve Launchpad worker and reviewer roles

## Done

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

## Deviations

The design described display-only resolution helpers. I also repair the draft roster (`fillPairGaps`) because a phase
entry with no worker would otherwise either fail `Draft.Result` validation or be silently normalized to the catalog's
first harness, making `Selection` contradict the resolved rows. `resolveLineup` fills from the pair before that
normalization runs.

## Open issues

- The 88-column `contentMaxWidth` clamp and the fresh-run `Next up` block are untouched; both belong to Task 2.
- The pair summary line still repeats the worker/reviewer models shown on the resolved rows; Task 2 removes that
  duplication.
- `effectiveRunRoles` picks the first non-empty reviewer list across phases. When phases truly use different reviewer
  lists it shows the first plus an override count rather than every list; the inline schedule in Task 2 will show each
  phase's own reviewers.

## Next-phase notes

- `effectiveRunRoles`, `resolveLineup`, and `pairRecord` are ready to feed the Task 2 `renderLaunchpadPlan` rows without
  re-reading Phase 1.
- `fillPairGaps` runs after draft construction and on every style change. If Task 2 adds phase-schedule rows that read
  `f.roster`, they will see the repaired pair lineups.
- `ResumeInfo.View` is still absent; Task 2 adds it for completed-phase telemetry.

## Commit

fix(tui): resolve Launchpad pair roles

A Pair preset could show its models in the banner while the Worker and Reviewers rows beneath said none or no review,
and a mixed roster read only Phase 1's empty reviewer list. Resolving the effective run lineup keeps the rows and the
committed Selection consistent with the run that will actually start.
