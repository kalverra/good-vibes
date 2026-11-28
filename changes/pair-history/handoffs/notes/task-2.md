# Task 2 handoff

## Done

- Added `suggestTail` (2) and trimmed the suggestion list to it whenever `usedPairs` returned a lineup, so the used
  lineups keep most of the short list. With no used lineup all three suggestions still appear.
- Added a `ResolvePairs` test that checks all three suggestions with an empty store and one used lineup plus two
  suggestions with history.
- Added a `PlanStart` test that stores 23 runs of DeepSeek + Sonnet, 6 of DeepSeek + Opus, and one newer run of another
  lineup; the plan opens on the DeepSeek + Sonnet pair labeled `Pair · used` with its reason line, even though the
  catalog ranks unused models cheapest.

## Deviations

None.

## Open issues

- The suggestion trim follows `usedPairs` before the `add` collapse, so a used lineup that repeats one of the first two
  suggestions can leave fewer than two suggestions on screen. This matches the task's "first two suggestions" wording.

## Next-phase notes

- The docs task still owns `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and the `source` row in
  `docs/reference/run-state.md`; `config.md` still says up to three suggestions follow used lineups.
- Phase 2's `PairHarness` and `PairInput.Resolve` work is unchanged by this task.

## Commit

Trim the suggestion tail after used lineups

Used lineups now lead the start screen, so showing all three suggestions after them crowded the purpose-built habit.
Keeping only the first two leaves room for one untried option without hiding the person's own lineup.
