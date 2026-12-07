# Phase 1 fix

## Done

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

None. The design's pair semantics are unchanged; only the duplication the reviewer named moved into one helper.

## Open issues

- The style fallback fills the display only. A saved phase with an empty worker and no pair still fails `Roles.Validate`
  on submit, which is pre-existing behavior and outside this phase's scope.

## Next-phase notes

- `launchpadMaxWidth` and `narrowLaunchpadWidth` in `internal/tui/styles.go` are the width contract the phase schedule
  should reuse.
- `EffectiveRunRoles` resolves across phases, so the schedule can read the same worker/reviewer values without a second
  resolution path.

## Commit

fix(tui): close launchpad review gaps

The review found missing docs, unrelated doc reflows, a pair-fill rule copied three times, and untested fallback
branches. The fix aligns the docs with the widened resume-only screen, reverts the noise, centralizes the pair fill, and
pins every new branch with a test.
