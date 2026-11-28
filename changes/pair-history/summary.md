---
slug: pair-history
run: 20261128-015001-pair-history
outcome: done
generated: 2026-11-28T02:29:34Z
---

# Run summary: pair-history

## Outcome

- Status: done
- Branch: pair-history
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 2
- Checkpoints: 7
- Duration: 36m23s
- Cost: $0.91
- Fresh input tokens: 640440
- Cache read tokens: 16086132
- Cache write tokens: 125390
- Output tokens: 120655

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1229273 | $0.49 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 15743344 | $0.42 |

## Phases

### Phase 1: Offer the lineups from run history

Tasks:

- [x] Derive a lineup from any saved run, group equal lineups, and offer up to three ranked by use as `used` pairs ahead of suggestions, replacing `lastUsedPair`. Cover the old run shapes, ties, the window, and the nil brief. The `PairSourceLabel` text changes from `last used` to `used`, and the GLOSSARY.md **Pair** and **Start plan** entries change `last used` to `used`, amending the glossary as the proposal declares.
- [x] Add only the first two suggestions after used lineups, and all three when none exist. Test that the plan opens on the most used lineup when no flag, profile, or config pair applies.
- [x] Docs: update `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and the `source` row in `docs/reference/run-state.md` to describe used lineups, the window, and the label.

Phase totals: 3 checkpoints, 14m40s, $0.22, 9144876 input / 54926 output / 8814408 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Keep the offer true to this machine

Tasks:

- [x] Replace `PairInput.Installed` with `Harnesses map[string]PairHarness` end to end (`StartInput`, `cli`, and an exported `Catalog.PairHarnesses`), and drop a used lineup whose harness is not installed or whose exact model is missing from a non-empty list.
- [x] Add `PairInput.Resolve`, wired from `Catalog.ModelFor`, so tier and exact-model spellings of one model count as one lineup, and the availability check reads the resolved model.
- [x] Docs: note in `docs/concepts/orchestrated-runs.md` that a used lineup is offered only while its harness and model are available.

Phase totals: 4 checkpoints, 21m8s, $0.69, 7600724 input / 62661 output / 7178014 cache read / 125390 cache write tokens

Checkpoints: task-4, task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Replace `PairInput.Installed` with `Harnesses map[string]PairHarness` end to end (`StartInput`, `cli`, and an exported `Catalog.PairHarnesses`), and drop a used lineup whose harness is not installed or whose exact model is missing from a non-empty list.

- Replaced `PairInput.Installed map[string]bool` with `Harnesses map[string]PairHarness` in `PairInput`,
  `StartInput`, and `PlanStart`.
- Exported `tui.Catalog.harnessChecks` as `PairHarnesses` and wired both `cli` start paths to
  `catalog.PairHarnesses()`; removed the now-unused `Catalog.InstalledHarnesses` and pointed its test at
  `PairHarnesses`.
- Renamed `pairInstalled` to `pairAvailable`, which drops a used lineup when a probed harness is not installed or when a
  role names an exact model that is absent from a non-empty model list. A harness never probed, an empty model list, and
  a nil map keep the lineup.
- Added a table test covering listed models, an absent worker or reviewer model, an uninstalled harness, a never-probed
  harness, an empty model list, and a nil map.

### Task 5: Add `PairInput.Resolve`, wired from `Catalog.ModelFor`, so tier and exact-model spellings of one model count as one lineup, and the availability check reads the resolved model.

- Added `Resolve func(Role) string` to `PairInput` and `StartInput`, and passed it from `PlanStart`.
- Wired both `cli` start paths to `catalog.ModelFor`, so history resolves a tier to its exact model.
- Grouped used lineups by a resolved key (`opencode:mid` and `opencode@deepseek` share one count), while the offered
  record keeps the newest run's spelling.
- Made `pairAvailable` check a tier role's resolved model against a non-empty model list.
- Added tests for spelling grouping through `usedPairs` and `StartInput`, and for a resolved tier model that is listed,
  absent, uncheckable on an empty list, and uncheckable with a nil `Resolve`.

### Task 6: Docs: note in `docs/concepts/orchestrated-runs.md` that a used lineup is offered only while its harness and model are available.

- `docs/concepts/orchestrated-runs.md` now says a used lineup is offered only while its harness and model are
  available, naming the three cases that still keep it: a harness never probed, an empty model list, and a bare role.
- The same paragraph notes that a tier and its exact-model spelling share a count.
- Raised the doc's `max_lines` budget from 1290 to 1295 and extended its reason, because the paragraph already sat at
  the cap and the note needed two more prose lines.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/implement-sessions.md — still true: it names `catalog.go` only as a covered file and describes discovery and picking, and nothing it says touches `PairHarnesses` or the removed `InstalledHarnesses`. (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: its pair line says the screen opens with its header focused when the change resolves a pair, which holds now that a used lineup is the first pair, and nothing in it mentions `last used`. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the `implement` flag text covers `--pair`, profiles, and `rating_pairs`, and makes no claim about history or the label. (claude@claude-sonnet-5-5)
