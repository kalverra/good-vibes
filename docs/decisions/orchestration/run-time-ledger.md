---
id: adr-run-time-ledger
title: Show where a run's time goes
type: decision
summary: Record where each run's time goes in one ledger, show it live and in the run summary, and point workers at the one test run the gate can reuse.
area: orchestration
touched:
    - GLOSSARY.md
    - internal/analyze
    - internal/harness
    - internal/harness/testdata
    - internal/orchestrate
    - internal/runner
    - internal/tui
related:
    - analyze-reviews
    - commands
    - glossary
    - herdr
    - implement-sessions
    - orchestrated-runs
    - run-state
closed: "2026-12-03"
---

# Show where a run's time goes

## Context

A run of `fix-command` took 1h13m, and nothing in the run record says why. The numbers below came from reading
`state.json`, the verify logs, and the opencode database by hand.

| Bucket | Time |
| --- | ---: |
| Worker model time | 30m |
| Worker commands | 23m |
| Gate verify | 19m |
| Final review | 2m |
| Close-out and glue | 2m |

Two findings sit under those numbers:

- **Go tests ran twice.** The worker ran `go test -short ./...` itself at the end of every task, 14m of its 23m of
  command time. Then the gate ran the same suite again, about 2m per task. The worker prompt already says to use
  `good-vibes verify`, which records a pass the gate can reuse. The worker's raw command left no record, so the gate
  could not reuse it.
- **A failed cheap check threw away an expensive one.** Lint failed while `test` ran beside it, so the 2m30s test result
  was discarded and the rerun cost 89s more.

Today's views each show a slice, and none shows the whole:

```mermaid
flowchart LR
  STATE[run state: task windows, check durations] --> DASH[dashboard: per-task time and cost]
  STATE --> SUM[summary.md: totals by phase]
  STATE --> AN[analyze: worker, verify, other medians]
  OC[opencode database: timed steps] -.->|read by hand| PERSON[person]
```

The dashboard shows a task's wall time. `analyze` splits time into worker, verify, and "other", and "other" mixes review
with everything unrecorded. No view splits worker time into model and commands, names the slow command, or shows a run
while it is still going. The person who wants to know why a run is slow has to go digging.

## Goals and non-goals

Why now: runs are the main cost of using `good-vibes`, and an hour-long run for a seven-task change is the kind of thing
people stop waiting for. We cannot fix time we cannot see.

Success looks like this:

- During a run, the dashboard shows where the time is going so far.
- At the end, `summary.md` has a "Where the time went" table that adds up to the run's wall time, so no bucket hides in
  a residual.
- The table names the biggest single commands and flags duplicate work: a command the worker ran that a gate check runs
  again.
- A worker's full test run goes through the binary, so the gate reuses it. A run like `fix-command` saves most of the
  gate's `test` time.

Non-goals:

- Changing what the gate runs, how checks are ordered, or how checks run in parallel. The failed-lint case above is a
  separate lever for `analyze`.
- Cost accounting. `Usage` already tracks it, and this change only adds time.
- Timing detail for harnesses that record none. They show worker time as one bucket.
- Backfilling old runs.

## Decision

Add one time ledger to the run record. Each turn and each gate adds entries to it, tagged with a bucket. The views read
it through the run view, as they read usage today.

### Before

```mermaid
flowchart LR
  TURN[worker turn] --> WIN[task window: one duration]
  GATE[gate] --> CHK[check durations]
  WIN --> VIEWS[dashboard, summary, analyze]
  CHK --> VIEWS
```

### After

```mermaid
flowchart LR
  TURN[worker turn] --> LEDGER[time ledger]
  HARNESS[harness transcript or database] -->|model and command time| LEDGER
  GATE[gate] -->|check time, reused or ran| LEDGER
  REVIEW[reviewer turn] --> LEDGER
  LEDGER --> VIEW[run view]
  VIEW --> DASH[dashboard: live strip]
  VIEW --> SUM[summary.md: Where the time went]
  VIEW --> AN[analyze]
```

The ledger has these buckets: worker model, worker commands, gate checks, review, and idle or merge time. The idle
bucket is what is left of the wall clock, so the buckets always add up. Command time is grouped by what the command is
(test, build, lint, other), and a command that matches a configured check is marked as one. That mark is what lets the
summary say "the worker ran the suite the gate ran again."

Where a harness reports model and command time, the ledger records both. Where it does not, the whole turn is worker
time and the table says the split is unknown. The ledger is written as turns finish, so a running view and the final
summary read the same data.

The test fix rides on the same mark. The worker prompt names the check's exact command next to its `verify` name and
says to run the full check through the binary and use raw commands only for narrow runs. The ledger then measures
whether the prompt worked: a full-suite command that runs raw shows up as duplicate work.

Why this beats the alternatives:

- **More code in `analyze`.** It reads finished runs, so it cannot show a run in flight, and it reads state that lacks
  the model and command split.
- **Intercepting the worker's shell commands to reuse them.** It needs a hook in every harness, and a reused pass the
  binary did not record is a pass it cannot trust. A better prompt plus a measurement costs less, and the measurement
  tells us if we need more.
- **Only a prompt change.** We could not tell whether it worked. The ledger is the check.

`complexity` is medium: the change adds one record shape and reads it in the orchestrate loop, the run view, the
dashboard, and the summary, and each harness reports time differently. `risk` is medium: it touches the saved run state,
which older runs must still load, and the dashboard rendering is only partly covered by tests. A bug here loses a
display or a prompt hint, not a run, so risk stays below high.

## Overview

The run now records time in buckets and every view reads one pure function. A hosted harness fills model and command
time per turn; each gate records its wall time and a whole-run per-check tally; each turn's shell commands join the run
record. `BuildTimeLedger` turns those inputs into rows and duplicate-work findings, and the summary, dashboard, and
`analyze` all render from it. The worker prompt now pairs every check with its `verify` name so a full run goes through
the binary and the gate can reuse it.

```mermaid
flowchart LR
  subgraph before[Before]
    T1[turn] --> W1[task window: one duration]
    G1[gate] --> C1[check rows]
    W1 --> V1[dashboard, summary, analyze]
    C1 --> V1
  end
  subgraph after[After]
    H2[harness export] -->|model and command time| U2[Usage: model, command, verify ms]
    T2[turn] -->|shell commands| CL2[Run.Commands]
    G2[gate] -->|wall time| U2
    G2 -->|per-check tally| GT2[Run.GateChecks]
    U2 --> L2[BuildTimeLedger]
    CL2 --> L2
    GT2 --> L2
    L2 --> S2[summary.md: Where the time went]
    L2 --> D2[dashboard: Time block]
    U2 --> A2[analyze: worker split]
    P2[worker prompt: check plus command] -.->|fewer raw full runs| CL2
  end
```

## Consequences

- **Easier:** Seeing why a run is slow. The summary adds up to the run's duration, the dashboard shows the same buckets
  live, and `analyze` splits worker time into model, commands, and other.
- **Easier:** Reusing gate work. The worker prompt names each check beside its exact command, so a full run is recorded
  through the binary and the gate takes the pass instead of repeating it.
- **Easier:** Judging whether that prompt works. Duplicate rows compare the worker's raw command time with every gate
  run of the same check over the whole run, not just the last surviving verify rows.
- **Harder:** Adding a harness. A harness that wants a split must implement the optional command log and report model
  and command time; otherwise its runs show one unsplit worker row.
- **Harder:** Reading the table with parallel lanes. Buckets sum past the duration and an `Overlap` row names the
  excess, so a reader reconciles `Duration = sum(buckets) - Overlap` instead of reading a simple total.
- **Harder:** Widening duplicate detection. It depends on normalized text matching a configured `run` exactly, so a flag
  variant is silently not a duplicate.
- **Revisit:** `Run.Commands` is run-wide and includes reviewer and close-out turns, so a reviewer's full check also
  appears as duplicate work.
- **Revisit:** The 30-slowest command cap can drop a fast repeated full check from the duplicate list even though its
  runs are real.
- **Revisit:** Final and resync gate wall time still lands in `Other`, because only per-task and phase verify attempts
  record `VerifyMS`. The Gate checks row therefore understates the gate.

## Alternatives considered

- **Extend `analyze` alone.** It reads finished runs, so it cannot show a run in flight, and the saved state had no
  model or command split to read.
- **Add a separate ledger struct beside `Usage`.** It would have to copy the rollup rules for unlanded lanes, in-flight
  windows, and landing. Riding on `Usage` keeps one rollup.
- **Parse the worker's pane log.** It is a truncated scrape with no timestamps, so it cannot yield model or command
  time.
- **Read `opencode.db` with SQLite.** The binary has no database driver, and adding one changes how it builds and ships.
  A captured `opencode session export` carries the timing instead.
- **Intercept or rewrite the worker's shell commands.** It needs a hook in every harness, and a pass the binary did not
  record cannot be trusted for reuse. A better prompt plus a measurement costs less.
- **A dashboard golden-file harness.** The `internal/tui` suite has none; the new tests render frames and assert on the
  `Time` block directly, which covers the layouts without adding new test machinery.

## Implementation notes

- The plan expected the final and resync gates to record `VerifyMS` through `lane.verifyAttempt`, but both call
  `verifyCommands` directly and a resync has no open task window. Verify time is still recorded only for attempt-driven
  gates; the final fix added a separate run-level `GateChecks` tally so duplicate work could still count every gate.
- A gate tally counts live runs, reused passes, and live time per configured check, and it survives later gates that
  replace a lane's check rows. This is what makes the duplicate line cover the whole run.
- The overlap case is a positive `Overlap` row, not a negative `Other` row. The table sums past the duration by design;
  the design's "table still adds up" wording reads as additive, but a negative row would have hidden the excess.
- OpenCode's adapter holds a one-shot pending export so usage and commands share a single `opencode session export` call
  per turn instead of reading the session twice.
- Command text is normalized before merging: a leading `cd <dir> &&` is dropped, the text is cut at the first pipe,
  `2>&1`, or `;`, and space runs collapse. Different spellings of one command become one entry; a differently flagged
  command does not.
- A check's `quick` form never matches, so a narrow run is not flagged as duplicate work. A command matching a full
  check only counts when its normalized text equals the configured `run` exactly.
- Commands are saved with the lane's next save, not immediately after a turn, so a hard kill can lose the turn's
  commands the same way it loses the open usage window.
- `analyze` splits only when every selected run recorded model or command time. One old run in a mixed window keeps the
  whole-worker figure for the set.
- The dashboard's Usage pane is capped at half the body height, so on an 80x24 terminal a six-bucket run can push the
  `Roles` table below the visible pane.
- All new state fields are `omitempty` and zero-safe, and an old run loads and renders without them. The summary's
  `## Where the time went` section is absent when no ledger field was recorded, so older summaries are byte-identical.
- The prompt's check list is capped at eight entries in config order and skips a check with no `run`; the final worker
  keeps its single `--exec` example because the final gate always runs fresh.

## Follow-ups

- Record final and resync gate wall time in `VerifyMS`, either by opening a window for the resync gate or by adding gate
  time at the run scope, so the Gate checks bucket covers every gate the run actually ran.
- Keep a small per-check hit tally beside `Run.Commands` so duplicate work survives the 30-slowest cap, then join the
  duplicate list to that tally instead of only the retained command rows.
- Decide whether duplicate work should count only worker commands. If it should, record a role on each command and
  filter; if it should stay run-wide, say so in the summary wording.
- Implement `harness.CommandLog` for Claude and agy so their runs get a model and command split and the slowest-commands
  table, not one unsplit worker row.
- Give the dashboard's Usage view room for the Time block at short terminal heights, so a run with many buckets cannot
  clip the `Roles` table.
- Let `analyze` report the worker split per run rather than all-or-nothing, so one old run in a window does not hide the
  split for newer runs.

## Docs checked

- docs/concepts/implement-sessions.md — still true: it covers the OpenCode grant and sessions, and "the turn's usage
  still lands where `opencode_ledger` looks" still holds. The shared pending export changes no behavior it states.
  (claude@claude-sonnet-5-5)
- docs/guides/analyze-reviews.md — still true: the text view still prints coverage, clusters, verify time, one task-time
  line, and levers. The split is an optional detail of that line, documented in commands.md, and the guide's digest
  advice stays valid. (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: the runner still reads the harness store after each turn and reports deltas, and
  the unreadable-store warning is unchanged. The model and command split and the `u` Time block are described in
  orchestrated-runs.md, which owns them. (claude@claude-sonnet-5-5)
