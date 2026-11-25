---
slug: review-analysis
run: 20261125-040449-review-analysis
outcome: done
generated: 2026-11-25T05:13:37Z
---

# Run summary: review-analysis

## Outcome

- Status: done
- Branch: review-analysis
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 58m12s
- Cost: $1.82
- Fresh input tokens: 1431857
- Cache read tokens: 58132493
- Cache write tokens: 131579
- Output tokens: 331285

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 57899585 | $1.15 |
| claude-sonnet-5-5 | 2127629 | $0.67 |

## Phases

### Phase 1: Recurring findings

Tasks:

- [x] Add `gate.ParseLog` beside `Result.Log`, returning each check's name, status, duration, and reuse note, with a round-trip test over every status and the duration spellings the writer produces
- [x] Add `internal/analyze` and `good-vibes analyze [--json] [--since] [--change] [--runs]`: load runs from `orchestrate.Store`, parse findings (current and legacy grammar), cluster them, and print coverage and clusters as text and as the digest JSON, with the fixture project, golden files, and the `.gitignore` exception

Phase totals: 2 checkpoints, 15m31s, $0.32, 12772515 input / 92238 output / 12310526 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `gate.ParseLog` beside `Result.Log`, returning each check's name, status, duration, and reuse note, with a round-trip test over every status and the duration spellings the writer produces

- Added `gate.LogCheck` and `gate.ParseLog` in `internal/gate/log.go`, beside `Result.Log`.
- `ParseLog` returns each check's name, status, duration, and reuse note. It reads only the writer's strict header shape inside `## Checks`, so output headings and logs from before the header format yield no checks rather than an error. A header with an unreadable duration returns an error.
- Added `internal/gate/log_test.go`: a round trip over passed, failed, skipped, and reused checks, the `0s`, `4.1s`, and `1m3s` duration spellings, ignored output headings, a legacy log, an empty gate, and a bad duration.

### Task 2: Add `internal/analyze` and `good-vibes analyze [--json] [--since] [--change] [--runs]`: load runs from `orchestrate.Store`, parse findings (current and legacy grammar), cluster them, and print coverage and clusters as text and as the digest JSON, with the fixture project, golden files, and the `.gitignore` exception

- Added `internal/analyze`, which loads runs from `orchestrate.Store`, reads both review-file name grammars, parses current and legacy findings through `orchestrate.ParseVerdict`, and reports coverage in the digest.
- Groups findings with a deterministic token overlap and union-find, then reports count, runs, changes, tasks, first/last seen, reviewer and category mix, top paths and packages, shortest quotes, and `repeated_next_round`.
- Added `good-vibes analyze` with `--json`, `--since`, `--change`, `--runs`, and `--full`; the text view prints coverage and the cluster table.
- Added the fixture project with a current run, a legacy run, a stopped run, a corrupt verdict, and golden JSON and text files, plus the `.gitignore` exception.

### Phase 2: Timetable and levers

Tasks:

- [x] Add the timetable to the digest: per task, phase, run, check, and review scope, with `other` derived and runs that lack timing counted in coverage only; print the verify-time table and task-time line in the text output
- [x] Add the levers (`defer-check`, `order-checks`, `coarser-review-cadence`, `guard-cluster`) with their thresholds in the digest, `--min-count` and `--min-runs` flags, and the inventory of verify checks, configured lenses, and known guard files

Phase totals: 2 checkpoints, 22m30s, $0.44, 25952075 input / 146838 output / 25601436 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the timetable to the digest: per task, phase, run, check, and review scope, with `other` derived and runs that lack timing counted in coverage only; print the verify-time table and task-time line in the text output

- Added `Digest.Timetable` with a run summary, a task summary, per-phase and per-task rows, per-check timing, and per-review-scope outcomes.
- Tasks and phases now carry wall, worker, verify, and derived `other` time; `other` is wall minus worker minus verify and is labeled review plus overhead.
- Verify logs are read through `gate.ParseLog`; task, phase, and final time is attributed by file name, and reused or skipped checks count as gates but contribute no time.
- The text output prints the verify-time table and the task-time line after the cluster table.
- The fixture gained worker role usage, a second verify log with a reused and a skipped check, and a timed stopped run.

### Task 4: Add the levers (`defer-check`, `order-checks`, `coarser-review-cadence`, `guard-cluster`) with their thresholds in the digest, `--min-count` and `--min-runs` flags, and the inventory of verify checks, configured lenses, and known guard files

- Added `Digest.Levers` with `defer-check`, `order-checks`, `coarser-review-cadence`, and `guard-cluster`. Each lever has a citable ID, a status, a summary, and structured evidence.
- `defer-check` emits one lever per check, with share of verify time, per-turn gate and failure counts, the failures it caught, phase-end coverage, final-gate coverage, and failures that reached the final gate.
- Added `Digest.Inventory` covering the per-turn and final gate checks, configured lenses with stages, guidance bytes, a short flag, and load errors, plus a presence table for known guard files.
- Added `--min-count` and `--min-runs`, rejected negative values, and printed a lever table with the fired count in the text view.
- Extended the fixture with a project config, a lens and guidance, guard files, and a final verify log with a failure; regenerated the goldens.

### Phase 3: Skill and docs

Tasks:

- [x] Add the embedded `analyze` skill (`name: gv-analyze`) with the rules above, including the lens suggestion rules, and the report path `.good-vibes/analysis/<timestamp>.md`; `init` writes it and `guide analyze` prints it
- [x] Docs: add `good-vibes analyze` and the digest fields to `docs/reference/commands.md`, a guide that explains how to read the report and act on a lever or a lens suggestion, a note in `docs/concepts/orchestrated-runs.md` on what a run folder keeps for analysis, the skill list in `README.md` and `AGENTS.md`, and a glossary entry for **Digest** (the deterministic summary `analyze` builds from run history)

Phase totals: 3 checkpoints, 18m59s, $1.03, 20216624 input / 84730 output / 19517915 cache read / 131579 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add the embedded `analyze` skill (`name: gv-analyze`) with the rules above, including the lens suggestion rules, and the report path `.good-vibes/analysis/<timestamp>.md`; `init` writes it and `guide analyze` prints it

- Added the embedded `gv-analyze` skill at `internal/templates/files/skills/analyze/SKILL.md`. It reads the digest,
  renames clusters, chooses a guard per theme, applies the lens suggestion rules, weighs fired levers, and writes the
  report to `.good-vibes/analysis/<timestamp>.md`.
- `init` and `update` write the skill through the existing embedded-skill walk, and `good-vibes guide analyze` prints it
  with no registry change.
- Added `TestAnalyzeSkillRules` and an init assertion for the new skill, and raised the expected embedded skill count to
  eight.

### Task 6: Docs: add `good-vibes analyze` and the digest fields to `docs/reference/commands.md`, a guide that explains how to read the report and act on a lever or a lens suggestion, a note in `docs/concepts/orchestrated-runs.md` on what a run folder keeps for analysis, the skill list in `README.md` and `AGENTS.md`, and a glossary entry for **Digest** (the deterministic summary `analyze` builds from run history)

- Added `good-vibes analyze` to `docs/reference/commands.md` with its flags, text-view sections, and every top-level digest key, and regenerated the Changes command table.
- Added `docs/guides/analyze-reviews.md`: how to run the digest, read coverage and clusters, choose a guard, weigh a speed lever, and decide whether a lens is warranted.
- Noted in `docs/concepts/orchestrated-runs.md` which run-folder files `analyze` reads and how older runs degrade.
- Added `gv-analyze` to the README feature and quickstart lists and to the AGENTS skill note, with the embedded `agents.md` template kept in step; updated `docs/guides/agent-access.md`.
- Added the **Digest** glossary entry, declared `amends: [readme]` on the proposal for the README guard, and refreshed `docs/llms.txt`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: the diff adds only a reader (`gate.ParseLog`) beside the verify log writer and leaves the writer's `### <check> (<status>, <duration>)` format unchanged, and the doc's added analyze paragraph and budget bump are gone. (claude@claude-sonnet-5-5)
