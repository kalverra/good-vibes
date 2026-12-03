# Close-out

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
- **Easier:** Judging whether that prompt works. Duplicate rows compare the worker's raw command time with every gate run
  of the same check over the whole run, not just the last surviving verify rows.
- **Harder:** Adding a harness. A harness that wants a split must implement the optional command log and report model and
  command time; otherwise its runs show one unsplit worker row.
- **Harder:** Reading the table with parallel lanes. Buckets sum past the duration and an `Overlap` row names the excess,
  so a reader reconciles `Duration = sum(buckets) - Overlap` instead of reading a simple total.
- **Harder:** Widening duplicate detection. It depends on normalized text matching a configured `run` exactly, so a flag
  variant is silently not a duplicate.
- **Revisit:** `Run.Commands` is run-wide and includes reviewer and close-out turns, so a reviewer's full check also
  appears as duplicate work.
- **Revisit:** The 30-slowest command cap can drop a fast repeated full check from the duplicate list even though its
  runs are real.
- **Revisit:** Final and resync gate wall time still lands in `Other`, because only per-task and phase verify attempts
  record `VerifyMS`. The Gate checks row therefore understates the gate.

## Alternatives considered

- **Extend `analyze` alone.** It reads finished runs, so it cannot show a run in flight, and the saved state had no model
  or command split to read.
- **Add a separate ledger struct beside `Usage`.** It would have to copy the rollup rules for unlanded lanes, in-flight
  windows, and landing. Riding on `Usage` keeps one rollup.
- **Parse the worker's pane log.** It is a truncated scrape with no timestamps, so it cannot yield model or command time.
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
