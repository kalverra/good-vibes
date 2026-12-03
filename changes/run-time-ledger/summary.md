---
slug: run-time-ledger
run: 20261203-202824-run-time-ledger
outcome: done
generated: 2026-12-03T21:34:59Z
---

# Run summary: run-time-ledger

## Outcome

- Status: done
- Branch: run-time-ledger
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 2
- Duration: 10m8s
- Cost: $0.73
- Fresh input tokens: 167387
- Cache read tokens: 9150031
- Cache write tokens: 119023
- Output tokens: 51538

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1631777 | $0.59 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 7856202 | $0.14 |

## Phases

### Phase 1: Record the time

Tasks:

- [x] Add `ModelMS`, `CommandMS`, and `VerifyMS` to `orchestrate.Usage` and `ModelMS` and `CommandMS` to `harness.Usage`, with `Add`, `mergeLeafEntry`, `Record`, and `Empty` handling them and a recorder method that adds a gate's wall time from `lane.verifyAttempt`. Tests cover the rollup for run, phase, lane, and task scopes, in-flight windows, and loading a saved run from before the change. Docs: the `usage` field list in `docs/concepts/orchestrated-runs.md` and the `Time ledger` term in `GLOSSARY.md`.
- [x] Add the optional `harness.CommandLog` interface and an OpenCode implementation, fill `ModelMS` and `CommandMS` in the OpenCode ledger, read the new command tail in `roleAdapter.usage`, and fold it into `Run.Commands` with normalization, `Kind`, `Check`, and the 30-entry cap. Begin by capturing a real `opencode session export` as a test fixture; if it carries no timing, stop and write that in the handoff. Tests cover merge, cap, an exact check match, a quick-form non-match, a changed ledger id, and a read error. Docs: the hosted-usage paragraph of `docs/concepts/orchestrated-runs.md`, and the `Run.Commands` field in `docs/reference/run-state.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `ModelMS`, `CommandMS`, and `VerifyMS` to `orchestrate.Usage` and `ModelMS` and `CommandMS` to `harness.Usage`, with `Add`, `mergeLeafEntry`, `Record`, and `Empty` handling them and a recorder method that adds a gate's wall time from `lane.verifyAttempt`. Tests cover the rollup for run, phase, lane, and task scopes, in-flight windows, and loading a saved run from before the change. Docs: the `usage` field list in `docs/concepts/orchestrated-runs.md` and the `Time ledger` term in `GLOSSARY.md`.

- Added `ModelMS`, `CommandMS`, and `VerifyMS` to `orchestrate.Usage`. `Add`, `mergeLeafEntry`, `Record`, and `Empty` handle all three, and a role entry keeps its own model and command time while a model entry stays time-free.
- Added `ModelMS` and `CommandMS` to `harness.Usage`, and made the runner's per-model delta subtract and sum both so a hosted ledger can report them.
- Added `recorder.RecordVerify` beside `RecordTurn` and wired `lane.verifyAttempt` to add the gate's wall time to the open window.
- Tests cover run, phase, lane, and task rollups, an in-flight gate window that saves and closes, an old saved run with no ledger fields, and the hosted usage delta.
- Docs: the `usage` field list and role split in `docs/concepts/orchestrated-runs.md`, plus the `Time ledger` term in `GLOSSARY.md`.

### Task 2: Add the optional `harness.CommandLog` interface and an OpenCode implementation, fill `ModelMS` and `CommandMS` in the OpenCode ledger, read the new command tail in `roleAdapter.usage`, and fold it into `Run.Commands` with normalization, `Kind`, `Check`, and the 30-entry cap. Begin by capturing a real `opencode session export` as a test fixture; if it carries no timing, stop and write that in the handoff. Tests cover merge, cap, an exact check match, a quick-form non-match, a changed ledger id, and a read error. Docs: the hosted-usage paragraph of `docs/concepts/orchestrated-runs.md`, and the `Run.Commands` field in `docs/reference/run-state.md`.

- Added `harness.CommandRun` and the optional `harness.CommandLog`, with `Result.Commands` carrying a turn's new shell commands.
- OpenCode now fills `ModelMS` and `CommandMS` from each message's stream and each shell tool's run, and returns shell commands in order from the same export.
- The runner returns only each turn's unseen command tail, resets its count on a new session or ledger id, and warns once on a read error.
- Added `Run.Commands` and `CommandStat`: commands merge by normalized text, classify as `test`, `build`, `lint`, or `other`, match a configured full check (never a `quick` form), and keep the 30 slowest.
- Tests cover a real export fixture, merge, the cap, exact check matching, quick-form non-matching, a changed ledger id, and a read error. Docs: the hosted-usage paragraph and the `Commands` section of `docs/reference/run-state.md`.

### Phase 2: Show the time

Tasks:

- [x] Add `TimeLedger` with the rows, `Overlap`, duplicate work, and the split-unknown label, then write the `## Where the time went` section of `summary.md` only when the run recorded any ledger field. Tests cover a full run, a run with no split, an overlap, an old run's unchanged golden file, and a table that sums to the Duration. Docs: the summary paragraph of `docs/concepts/orchestrated-runs.md`.
- [x] Add the `Time` block to the dashboard's Usage view in the plain, wide, and hosted layouts, from the same function. Tests are golden frames with and without ledger data. Docs: the `u` paragraph of `docs/concepts/orchestrated-runs.md`.
- [x] Split `analyze`'s `Task time` worker figure into model, commands, and other for runs that recorded it, and leave the line alone for runs that did not. Tests cover a mixed set of runs. Docs: the `analyze` entry in `docs/reference/commands.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `TimeLedger` with the rows, `Overlap`, duplicate work, and the split-unknown label, then write the `## Where the time went` section of `summary.md` only when the run recorded any ledger field. Tests cover a full run, a run with no split, an overlap, an old run's unchanged golden file, and a table that sums to the Duration. Docs: the summary paragraph of `docs/concepts/orchestrated-runs.md`.

- Added `orchestrate.TimeLedger` and `BuildTimeLedger`: buckets for worker model, worker commands, worker other,
  gate checks, review, and other, with shares that add up to the run's Duration.
- Added the `Overlap` row and `OverlapMS` for parallel lanes, and the `Worker (split unknown)` row for a harness with no
  split.
- Added duplicate work by joining each `CommandStat.Check` to the run's surviving gate rows, with live gate runs, gate
  reuse, and command time kept apart.
- Added `Run.CheckRows` so a view can gather the sequential lane's, group lanes', and final gate's check rows.
- Wrote `## Where the time went` in `summary.md` after `## Totals`: bucket table, up to five slowest commands, and one
  bullet per duplicate. The section is absent when no ledger field was recorded.
- Updated the summary paragraph of `docs/concepts/orchestrated-runs.md` and raised its line budget for the new bullet.

### Task 4: Add the `Time` block to the dashboard's Usage view in the plain, wide, and hosted layouts, from the same function. Tests are golden frames with and without ledger data. Docs: the `u` paragraph of `docs/concepts/orchestrated-runs.md`.

- Added a `Time` block to the dashboard's Usage pane, above `Roles`, with one line per `BuildTimeLedger` bucket:
  duration, share, and a ten-cell bar.
- The block appears only when the run view's usage has a ledger field, so older runs keep their token, model, and role
  tables unchanged; it passes `Run.Commands` and `Run.CheckRows()` to the same function the summary uses and guards a
  nil run.
- Added frame tests for the plain, wide, and hosted layouts with ledger data, the same three layouts without it, and a
  unit test for the bar's rounding and clamping.
- Updated the `u` paragraph of `docs/concepts/orchestrated-runs.md` and raised its line budget by two for the new text.

### Task 5: Split `analyze`'s `Task time` worker figure into model, commands, and other for runs that recorded it, and leave the line alone for runs that did not. Tests cover a mixed set of runs. Docs: the `analyze` entry in `docs/reference/commands.md`.

- `analyze`'s `TimingSummary` now carries `ModelMS`, `CommandMS`, and `Split`, filled from each checkpoint's worker role
  entry, so run, task, and phase summaries expose the worker split.
- The `Task time` line shows `worker 10m0s (model 5m0s · commands 2m30s · other 2m30s)` when every selected run recorded
  the split, and keeps today's whole-worker line otherwise.
- The new JSON fields are `omitempty`, so an old run's digest and the existing golden files stay byte-identical.
- Tests cover an all-split set, a mixed set that keeps the whole worker figure, and the rendered text line.
- Updated the `analyze` entry in `docs/reference/commands.md` and raised its line budget by two for the new sentence.

### Phase 3: Point workers at the check the gate reuses

Tasks:

- [x] List every configured check with its exact command in `verifyHints` for per-turn prompts, capped at eight and skipping a check with no `run`, with the narrower-run line kept and the final worker's wording unchanged. Tests cover a config with and without `quick` forms, more than eight checks, and a check with no `run`. Docs: the worker prompt paragraph of `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 9m8s, $0.71, 8905547 input / 45334 output / 8651047 cache read / 119023 cache write tokens

Checkpoints: sync, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: List every configured check with its exact command in `verifyHints` for per-turn prompts, capped at eight and skipping a check with no `run`, with the narrower-run line kept and the final worker's wording unchanged. Tests cover a config with and without `quick` forms, more than eight checks, and a check with no `run`. Docs: the worker prompt paragraph of `docs/concepts/orchestrated-runs.md`.

- `verifyHints` now lists each configured check beside the exact command it runs, in config order, so `test` and `lint`
  appear next to the raw commands a worker might otherwise reach for.
- The list caps at eight checks and skips a check with no `run`; when nothing is left to name, the hint is empty rather
  than pointing at an empty command.
- The narrower-run line is kept, showing the first check that has a `quick` form through `good-vibes verify --exec --`.
- The final worker's wording is unchanged: it still shows one example through `--exec` because the final gate never
  reuses a pass.
- Tests cover configs with and without `quick` forms, more than eight checks, a check with no `run`, and the final
  worker's single example. The worker prompt paragraph of `docs/concepts/orchestrated-runs.md` describes the new list.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: main f880300 → 2339d47; resolved changes/run-time-ledger/design.md, changes/run-time-ledger/proposal.md; folded 6 checkpoint(s)
- Recipe: ask

## Docs checked

- docs/concepts/implement-sessions.md — still true: it covers the OpenCode grant and sessions, and "the turn's usage still lands where `opencode_ledger` looks" still holds. The shared pending export changes no behavior it states. (claude@claude-sonnet-5-5)
- docs/guides/analyze-reviews.md — still true: the text view still prints coverage, clusters, verify time, one task-time line, and levers. The split is an optional detail of that line, documented in commands.md, and the guide's digest advice stays valid. (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: the runner still reads the harness store after each turn and reports deltas, and the unreadable-store warning is unchanged. The model and command split and the `u` Time block are described in orchestrated-runs.md, which owns them. (claude@claude-sonnet-5-5)
