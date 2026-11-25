# Task 2: Cross-run review analysis

## Done

- Added `internal/analyze`, which loads runs from `orchestrate.Store`, reads both review-file name grammars, parses current and legacy findings through `orchestrate.ParseVerdict`, and reports coverage in the digest.
- Groups findings with a deterministic token overlap and union-find, then reports count, runs, changes, tasks, first/last seen, reviewer and category mix, top paths and packages, shortest quotes, and `repeated_next_round`.
- Added `good-vibes analyze` with `--json`, `--since`, `--change`, `--runs`, and `--full`; the text view prints coverage and the cluster table.
- Added the fixture project with a current run, a legacy run, a stopped run, a corrupt verdict, and golden JSON and text files, plus the `.gitignore` exception.

## Deviations

- `ParseVerdict` drops legacy `blocker:` and `nit:` labels before returning issues, so the analyze reader rescans the verdict body to recover the label and uses it as the legacy category. The current `[Category]` grammar is read from the issue text.
- A cluster's `tasks` counts distinct `(run, phase, task)` work units, so the same task number in two changes counts twice. The design only said "tasks".
- `window.until` is written only when `--since` is set. A digest with no window therefore has no clock input and stays byte-stable across invocations.

## Open issues

- This repo's current history has 78 runs, 184 review files, and 87 findings, but no recurring cluster. Phase 3's skill must say the history is too thin rather than invent one.
- Real verdicts in the checked-out history use the legacy labels; the current `[Category] path — rule. Fix:` grammar is covered by the fixture and unit tests, not by real history yet.
- Path detection outside a bracketed location, and backtick classification, uses a known file-extension list. A new source type would need its extension added in `pathExtensions`.
- `--min-count` and `--min-runs` flags are not wired yet. `analyze.Options` already carries them, and the tests move the recurrence line through it.

## Next-phase notes

- The timetable can build on `runTimeline`, `hasTiming`, and the coverage counters already computed; `Finding.At` carries the checkpoint time for each task, phase, handoff, or final review.
- `Finding.taskKey` and `Finding.Round` are the keys for `repeated_next_round`; keep them when adding review-scope stats.
- `Cluster.Findings` appears under `--full`, and every cluster keeps its members in unexported form for levers such as `guard-cluster`.
- `Options.MinCount` and `Options.MinRuns` are ready for phase 2 flags; defaults stay three findings across two runs.

## Commit

Add cross-run review analysis command

Review findings sit in per-run folders that nobody reads across runs. The new analyze command loads them, clusters repeated findings, and prints coverage and a stable digest so later advice can build on recorded history.
