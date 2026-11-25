# Phase 1: Phase 1: Recurring findings

## Done

### Task 1: Add `gate.ParseLog` beside `Result.Log`, returning each check's name, status, duration, and reuse note, with a round-trip test over every status and the duration spellings the writer produces

- Added `gate.LogCheck` and `gate.ParseLog` in `internal/gate/log.go`, beside `Result.Log`.
- `ParseLog` returns each check's name, status, duration, and reuse note. It reads only the writer's strict header shape inside `## Checks`, so output headings and logs from before the header format yield no checks rather than an error. A header with an unreadable duration returns an error.
- Added `internal/gate/log_test.go`: a round trip over passed, failed, skipped, and reused checks, the `0s`, `4.1s`, and `1m3s` duration spellings, ignored output headings, a legacy log, an empty gate, and a bad duration.

### Task 2: Add `internal/analyze` and `good-vibes analyze [--json] [--since] [--change] [--runs]`: load runs from `orchestrate.Store`, parse findings (current and legacy grammar), cluster them, and print coverage and clusters as text and as the digest JSON, with the fixture project, golden files, and the `.gitignore` exception

- Added `internal/analyze`, which loads runs from `orchestrate.Store`, reads both review-file name grammars, parses current and legacy findings through `orchestrate.ParseVerdict`, and reports coverage in the digest.
- Groups findings with a deterministic token overlap and union-find, then reports count, runs, changes, tasks, first/last seen, reviewer and category mix, top paths and packages, shortest quotes, and `repeated_next_round`.
- Added `good-vibes analyze` with `--json`, `--since`, `--change`, `--runs`, and `--full`; the text view prints coverage and the cluster table.
- Added the fixture project with a current run, a legacy run, a stopped run, a corrupt verdict, and golden JSON and text files, plus the `.gitignore` exception.

## Deviations

### Task 2

- `ParseVerdict` drops legacy `blocker:` and `nit:` labels before returning issues, so the analyze reader rescans the verdict body to recover the label and uses it as the legacy category. The current `[Category]` grammar is read from the issue text.
- A cluster's `tasks` counts distinct `(run, phase, task)` work units, so the same task number in two changes counts twice. The design only said "tasks".
- `window.until` is written only when `--since` is set. A digest with no window therefore has no clock input and stays byte-stable across invocations.

## Open issues

### Task 2

- This repo's current history has 78 runs, 184 review files, and 87 findings, but no recurring cluster. Phase 3's skill must say the history is too thin rather than invent one.
- Real verdicts in the checked-out history use the legacy labels; the current `[Category] path — rule. Fix:` grammar is covered by the fixture and unit tests, not by real history yet.
- Path detection outside a bracketed location, and backtick classification, uses a known file-extension list. A new source type would need its extension added in `pathExtensions`.
- `--min-count` and `--min-runs` flags are not wired yet. `analyze.Options` already carries them, and the tests move the recurrence line through it.

## Next-phase notes

### Task 1

- A reused check parses with `Duration` zero and a non-empty `Reuse` note. That keeps a gate's verify time honest: the check did not run this time. Count reuse by `Reuse != ""`.
- `ParseLog` returns no checks for a log written before the `### <check> (<status>, <duration>)` header format; treat that as missing timing, not a corrupt file.

### Task 2

- The timetable can build on `runTimeline`, `hasTiming`, and the coverage counters already computed; `Finding.At` carries the checkpoint time for each task, phase, handoff, or final review.
- `Finding.taskKey` and `Finding.Round` are the keys for `repeated_next_round`; keep them when adding review-scope stats.
- `Cluster.Findings` appears under `--full`, and every cluster keeps its members in unexported form for levers such as `guard-cluster`.
- `Options.MinCount` and `Options.MinRuns` are ready for phase 2 flags; defaults stay three findings across two runs.

## Files touched

- `.gitignore`
- `internal/analyze/analyze.go`
- `internal/analyze/analyze_test.go`
- `internal/analyze/cluster.go`
- `internal/analyze/cluster_test.go`
- `internal/analyze/finding.go`
- `internal/analyze/finding_test.go`
- `internal/analyze/normalize.go`
- `internal/analyze/testdata/digest.golden.json`
- `internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change/final-review-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change/review-t1-a1-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change/review-t1-a2-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change/review-t2-a1-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change/state.json`
- `internal/analyze/testdata/project/.good-vibes/runs/20261101-090000-current-change/verify-p1-t1-a1.log`
- `internal/analyze/testdata/project/.good-vibes/runs/20261102-090000-legacy-change/handoff-p1-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261102-090000-legacy-change/review-t1-r1-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261102-090000-legacy-change/state.json`
- `internal/analyze/testdata/project/.good-vibes/runs/20261102-090000-legacy-change/verify-p1-t1-r1.log`
- `internal/analyze/testdata/project/.good-vibes/runs/20261103-090000-stopped-change/review-t1-r1-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261103-090000-stopped-change/state.json`
- `internal/analyze/testdata/project/.good-vibes/runs/20261104-090000-corrupt-change/review-t1-a2-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261104-090000-corrupt-change/review-t1-r1-1.md`
- `internal/analyze/testdata/project/.good-vibes/runs/20261104-090000-corrupt-change/state.json`
- `internal/analyze/testdata/text.golden.txt`
- `internal/analyze/text.go`
- `internal/cli/analyze.go`
- `internal/cli/analyze_test.go`
- `internal/cli/cli.go`
- `internal/gate/log.go`
- `internal/gate/log_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 4s, test 1m12.9s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
