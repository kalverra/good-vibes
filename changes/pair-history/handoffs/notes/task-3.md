# Task 3 note

## Done

- Updated `docs/concepts/orchestrated-runs.md` to label a history pair `used`, list up to three used lineups ahead of
  suggestions, and describe the newest-50-run window, use ranking, tie breaks, skipped shapes, and the two-suggestion
  tail.
- Updated `docs/reference/config.md` with the same resolve order, window, ranking, label, and suggestion-tail rules.
- Updated the `source` row in `docs/reference/run-state.md` so `history` means one of up to three used lineups from the
  newest 50 runs and says the screen labels it `used`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2's docs task still needs to add that a used lineup is offered only while its harness and exact model are
  available. These docs describe the phase 1 behavior without that model check.
- Tier and exact-model spellings still count as separate lineups until phase 2 adds `PairInput.Resolve`; these docs do
  not claim they group.

## Commit

Document used lineups in the run docs

The start screen now derives lineups from run history and labels them `used`, so the concept, config, and run-state
references must describe the newest-50-run window, the ranking, and the label instead of the old single history slot.
