# Phase 1: Phase 1: Offer the lineups from run history

## Done

### Task 1: Derive a lineup from any saved run, group equal lineups, and offer up to three ranked by use as `used` pairs ahead of suggestions, replacing `lastUsedPair`. Cover the old run shapes, ties, the window, and the nil brief. The `PairSourceLabel` text changes from `last used` to `used`, and the GLOSSARY.md **Pair** and **Start plan** entries change `last used` to `used`, amending the glossary as the proposal declares.

- Replaced `lastUsedPair` with `usedPairs`, which reads each of the newest 50 runs and derives its lineup from the saved
  pair, the roster, `Final`, or `Roles`; mixed or workerless runs are skipped.
- Grouped equal lineups by worker and reviewers, ranked them by count, then matching saved rating, then newest run, and
  offered up to three as `history`-sourced records ahead of suggestions. Each carries a `ran in N of the last 50 runs`
  reason.
- Guarded history behind a non-nil brief, the same rule suggestions follow, so pinned lineups add nothing.
- Changed `PairSourceLabel` from `last used` to `used`, and updated the GLOSSARY **Pair** and **Start plan** entries.
- Added tests for the old run shapes, use counts and one-offs, rating and newest ties, the window, the three-lineup limit,
  grouping with the newest name, and the nil brief.
- Added the missing `closed` date to `docs/decisions/adr-front-matter.md`, which the markdown rewrap made a changed doc
  and docs lint raised from a warning to an error.

### Task 2: Add only the first two suggestions after used lineups, and all three when none exist. Test that the plan opens on the most used lineup when no flag, profile, or config pair applies.

- Added `suggestTail` (2) and trimmed the suggestion list to it whenever `usedPairs` returned a lineup, so the used
  lineups keep most of the short list. With no used lineup all three suggestions still appear.
- Added a `ResolvePairs` test that checks all three suggestions with an empty store and one used lineup plus two
  suggestions with history.
- Added a `PlanStart` test that stores 23 runs of DeepSeek + Sonnet, 6 of DeepSeek + Opus, and one newer run of another
  lineup; the plan opens on the DeepSeek + Sonnet pair labeled `Pair · used` with its reason line, even though the
  catalog ranks unused models cheapest.

### Task 3: Docs: update `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and the `source` row in `docs/reference/run-state.md` to describe used lineups, the window, and the label.

- Updated `docs/concepts/orchestrated-runs.md` to label a history pair `used`, list up to three used lineups ahead of
  suggestions, and describe the newest-50-run window, use ranking, tie breaks, skipped shapes, and the two-suggestion
  tail.
- Updated `docs/reference/config.md` with the same resolve order, window, ranking, label, and suggestion-tail rules.
- Updated the `source` row in `docs/reference/run-state.md` so `history` means one of up to three used lineups from the
  newest 50 runs and says the screen labels it `used`.

## Deviations

None.

## Open issues

### Task 1

- `PairInput.Installed` still checks only harness names, so a used lineup whose exact model disappeared is offered until
  phase 2 replaces it with `PairHarness` checks.
- The reason line always says `of the last 50 runs`, even when the store holds fewer than 50 runs.

### Task 2

- The suggestion trim follows `usedPairs` before the `add` collapse, so a used lineup that repeats one of the first two
  suggestions can leave fewer than two suggestions on screen. This matches the task's "first two suggestions" wording.

## Next-phase notes

### Task 1

- Suggest trimming to `suggestTail` (2) after any used lineup belongs to the next task; suggestions are currently all
  added after the used lineups.
- Grouping uses the roles as saved. Phase 2 adds `PairInput.Resolve` so tier and exact-model spellings of one model share
  a count.
- Docs in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` still say `last used`; the docs task owns
  them.

### Task 2

- The docs task still owns `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and the `source` row in
  `docs/reference/run-state.md`; `config.md` still says up to three suggestions follow used lineups.
- Phase 2's `PairHarness` and `PairInput.Resolve` work is unchanged by this task.

### Task 3

- Phase 2's docs task still needs to add that a used lineup is offered only while its harness and exact model are
  available. These docs describe the phase 1 behavior without that model check.
- Tier and exact-model spellings still count as separate lineups until phase 2 adds `PairInput.Resolve`; these docs do
  not claim they group.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/adr-front-matter.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/orchestrate/pair.go`
- `internal/orchestrate/pair_test.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/startplan_test.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: markdown 100ms, docs 1.2s; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
