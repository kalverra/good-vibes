---
slug: run-time-ledger
status: implementing
created: "2026-12-03"
summary: Record where each run's time goes in one ledger, show it live and in the run summary, and point workers at the one test run the gate can reuse.
accepted_by:
    - adam
accepted_at: "2026-12-03T20:23:40Z"
area: orchestration
complexity: medium
risk: medium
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
