# Design: Show where a run's time goes

## Context

Time is recorded in three places today, and each one answers a different question.

- **Turn time by role.** `lane.addRoleDuration` calls `recorder.RecordTurn`, which adds the turn's wall clock to
  `Usage.Roles[role].DurationMS` inside the task's in-flight window. A role's entry is a leaf: scalars only. Reviewer
  roles are `reviewer-<n>`, and the worker is `worker`.
- **Window time.** `BeginWindow` and `CloseWindow` time a whole task from the first turn to the checkpoint, so the
  window includes verify, review, note turns, and glue. `Usage.DurationMS` at the run scope is the sum of those windows,
  and `summary.md` prints it as the run's Duration.
- **Check time.** `gate.Result` carries each check's duration and a `Reused` note, and `lane.verifyAttempt` is the one
  place a per-turn or phase gate runs. Nothing adds the gate's wall time to a usage total.

`Usage` is the one value every view reads: `Run.Usage(scope)` rolls it up for a run, phase, lane, or task, and the run
view, status feed, dashboard, summary, and `analyze` all take their numbers from it. `Add` sums two values and drops
nested breakdowns on leaf entries, and `Record` folds a harness delta into the total, a role, and a model.

Spend reaches `Usage` from two harness paths. A batch turn streams `Note{Usage}` values that `lane.recordUsage` folds. A
hosted turn, under the Herdr runner, has no stream: `roleAdapter.usage` in `internal/runner` reads the harness's own
session record through the optional `harness.Ledger` interface, subtracts the totals it saw last turn, and returns the
delta. OpenCode, Claude, and agy each implement `Ledger` in `internal/harness/*_ledger.go`. The `fix-command` run was a
hosted OpenCode run, so this is the path the numbers in the proposal came from.

```mermaid
flowchart TD
  subgraph today
    T[turn ends] --> RT[RecordTurn: role wall clock]
    T --> L[Ledger.SessionUsage: tokens, cost]
    L --> D[runner: delta against last read]
    D --> REC[recorder.Record: total, role, model]
    RT --> U[Usage in the task window]
    REC --> U
    V[verifyAttempt] -.->|check durations stay in gate.Result| G[state.checks]
  end
  U --> RV[run view] --> VIEWS[dashboard, summary, feed, analyze]
```

Two constraints shape the design:

- The orchestrate-side `Usage` has a rollup that already knows about unlanded lanes, in-flight windows, and unknown
  cost. A second structure beside it would need its own copy of those rules, so the ledger rides on `Usage`.
- The binary has no database driver and ships as one Go binary. The only way to read a hosted OpenCode session today is
  `opencode session export`, which the adapter already calls.

## Approach

The ledger is three new numbers on `Usage` and one run-level command list. Everything else is read-time arithmetic.

### What is recorded

```mermaid
classDiagram
  class Usage {
    DurationMS
    Roles
    Models
    ModelMS  "new: time the model spent streaming"
    CommandMS "new: time tools spent running"
    VerifyMS "new: wall time of gates"
  }
  class harnessUsage["harness.Usage"] {
    ModelMS "new"
    CommandMS "new"
  }
  class CommandStat {
    Command
    Kind
    Check
    Count
    DurationMS
  }
  class Run {
    Commands "new: at most 30 CommandStat, slowest first"
  }
  Usage <.. harnessUsage : Record adds the delta
  Run o-- CommandStat
```

- `harness.Usage` gains `ModelMS` and `CommandMS`. A harness that reports them fills them in per message; one that does
  not leaves them zero. Because the ledger totals are keyed by model and the runner already subtracts last turn's
  totals, the delta arithmetic needs no new code beyond the two fields.
- `orchestrate.Usage` gains the same two fields plus `VerifyMS`. `Record` adds the delta's two fields to the total and
  to the role's leaf entry, so a reviewer's own model and command time is kept per role. `Add` and `mergeLeafEntry` sum
  all three, `Empty` includes them, and every JSON field is `omitempty`, so an older run loads with zeros.
- `lane.verifyAttempt` adds the gate's wall time to `VerifyMS` through a new recorder method beside `RecordTurn`, so a
  task's verify attempts and an integration round's do. The final gate and the resync gate call `verifyCommands`
  directly, and a resync runs with no open task window, so neither adds to `VerifyMS` yet.
- A new optional interface `harness.CommandLog` returns a session's tool calls in order, each with its command text and
  duration. Only the shell tool counts. The runner remembers how many it has seen and passes the new tail to the lane,
  the way it remembers `counted` totals. OpenCode implements it from the same export it already reads. Claude and agy do
  not, so their turns show worker time unsplit.
- The recorder folds each new command into `Run.Commands` under the run lock. It merges by normalized text and keeps the
  30 slowest, so the record stays small for a long run.

A command's text is normalized before it is counted: a leading `cd <dir> &&` is dropped, anything from the first `|`,
`2>&1`, or `;` onward is cut, and runs of space collapse. That makes `go test -short ./... 2>&1 | tail -40` and
`go test -short ./...` one entry. The normalized text is then classified:

| Field | Rule |
| --- | --- |
| `Kind` | `test`, `build`, `lint`, or `other`, from the leading words of the text. A short fixed list, such as `go test` and `pytest` for test, `go build` and `make` for build, `golangci-lint`, `rumdl`, and `gofmt` for lint. |
| `Check` | The name of a configured check whose normalized `run` equals the text exactly, else empty. A check's `quick` form never matches, because a narrow run is the legitimate use. |

`Check` is what finds duplicate work. A command with a `Check` set was a full check the worker ran by hand.

### What is shown

The views compute the table from `Usage`, `Run.Commands`, and the run's gate rows, so there is one function and every
view agrees.

```mermaid
flowchart LR
  U[Usage at a scope] --> TL[TimeLedger: pure function]
  CMD[Run.Commands] --> TL
  CHK[gate rows: ran, reused] --> TL
  TL --> ROWS[buckets that sum to DurationMS]
  TL --> DUP[duplicate work: command, count, time, gate runs]
  ROWS --> SUM[summary.md]
  ROWS --> DASH[dashboard Usage view]
  ROWS --> AN[analyze task-time line]
```

`TimeLedger(usage, commands, checks)` lives in `orchestrate` next to `Usage` and returns:

| Row | From |
| --- | --- |
| Worker model | `ModelMS` on the `worker` role |
| Worker commands | `CommandMS` on the `worker` role |
| Worker other | worker `DurationMS` minus the two above, floored at zero. This is everything when the harness reports no split. |
| Gate checks | `VerifyMS` |
| Review | `DurationMS` summed over roles that start with `reviewer` |
| Other | total `DurationMS` minus every row above, floored at zero. It holds note turns, checkpoints, merges, and waiting. |

Rows therefore sum to the total unless parallel lanes overlap, where the sum can exceed it. Then `Other` is zero and the
function returns an `Overlap` row for the excess, so the table still adds up and says why. A zero row with no data is
hidden, and a run whose harness gave no split labels the worker row "Worker (split unknown)".

Duplicate work is a `Run.Commands` entry with a `Check` set, joined to that check's gate rows: "`go test -short ./...`:
18 runs, 14m; the gate ran `test` 9 times, 17m." The recorded command time is real; the point is that a pass recorded
through `good-vibes verify` would have been reused.

- **summary.md.** A `## Where the time went` section follows `## Totals`. It has the bucket table, then up to five
  slowest commands (`Command`, `Kind`, `Count`, `Time`), then one bullet per duplicate. The section appears only when
  the run recorded any ledger field, so older runs' summaries and their golden files stay as they are.
- **Dashboard.** The Usage view, which `u` toggles, gets a `Time` block above `Roles`: one line per row with the
  duration, a share, and a ten-cell bar. Buckets update when a turn or a gate finishes, so a turn in progress shows
  under its role's existing elapsed time and enters the buckets when it ends.
- **analyze.** The `Task time` line splits its worker figure into model, commands, and other when the runs recorded the
  split. Runs without one print the line as today.

### The prompt fix

`verifyHints` picks one example check, the first with a `quick` form, and shows `good-vibes verify <name>` for that one.
In `fix-command` that example was `markdown`, so a worker never saw `test` named and fell back to
`go test -short ./...`. The fix lists every check beside its command, so each raw command a worker might reach for has
its verify name next to it:

```text
Run a full check through the binary, never as the raw command. A pass is recorded, and the gate reuses it:
- `good-vibes verify test` runs `go test -short ./...`
- `good-vibes verify lint` runs `golangci-lint run ./...`
Use a raw command only for a narrower run: `go test ./internal/fix/`.
```

The list is capped at eight checks and skips a check with no `run`. The final worker keeps its `--exec` wording, because
the final gate always runs fresh. The ledger's duplicate rows measure whether the lines changed what workers do.

### Rejected options

- **A `Ledger` struct beside `Usage`.** It would copy the rollup rules for lanes, in-flight windows, and landing.
- **Parse the worker's pane log.** It is a truncated scrape with no timestamps.
- **Read `opencode.db` with SQLite.** The binary has no driver, and a driver changes how it builds and ships. If the
  export carries no timing, Phase 1's second task stops there; see Risks.
- **Intercept or rewrite the worker's shell commands.** It needs a hook in every harness, and a pass the binary did not
  record cannot be trusted.

### Terms

`GLOSSARY.md` gets one new term, `Time ledger`, in the task that adds the type. It does not reword `Usage`: the ledger's
fields sit on it but the term already says "active time", and no architecture edit is needed, because `orchestrate`
still owns usage and the views still read it through `runview`.

## Verification

End to end, on a fixture run with a fake OpenCode adapter that returns a fixed export:

- A hosted worker turn with 6m of model time, 3m of command time, and a 10m wall clock records `ModelMS`, `CommandMS`,
  and a worker-other row of 1m. The summary table rows add up to the run's Duration.
- A gate of 2m records `VerifyMS` once, and a second verify attempt in the same task adds to it.
- A worker that ran `go test -short ./... 2>&1 | tail -20` three times shows one `Run.Commands` entry with `Count` 3 and
  `Check` `test`; the summary lists it under duplicate work next to the gate's runs of `test`. A worker that ran
  `go test ./internal/fix/` shows `Kind` `test` and no `Check`.
- Two commands with different text but one normalized form merge. Thirty-one distinct commands keep the 30 slowest.
- A batch or Claude run with no timing prints no ledger fields; its summary has the `Worker (split unknown)` row, and an
  old run's `state.json` and golden summary load and render unchanged.
- Two parallel lanes whose turn times sum past the window show an `Overlap` row and no negative row.
- The dashboard's Usage view shows the `Time` block in the plain, wide, and hosted layouts, and a run with no ledger
  data shows none.
- `verifyHints` names every configured check and its command, drops a check with no `run`, caps at eight, and leaves the
  final worker's wording alone.

Edge cases: a harness that reports a message's `ModelMS` larger than the turn wall clock floors worker-other at zero; a
ledger id change starts a fresh command count, as it does for totals; a read error leaves the turn's split empty after
the existing one-time warning. The standard `go test`, `golangci-lint`, and `good-vibes check` commands cover the rest.

## Risks

- **The OpenCode export carries timing (confirmed).** A real `opencode session export` captured from this repository has
  `created`, `firstToken`, `streamed`, and `completed` on each assistant message and `created`, `ran`, and `completed`
  on each tool part. Task 2 pins it as `internal/harness/testdata/opencode-export.json`; model time is
  `streamed - created` and command time is each shell part's `ran` to `completed`. No database driver is needed.
- **The command classifier is a guess.** A short fixed list will mislabel a command it has not seen as `other`. The cost
  is a wrong group in a table, not a wrong total. The duplicate check does not use the classifier, only an exact match
  against the config.
- **Exact matching misses a variant.** `go test -short ./... -count=1` is not `go test -short ./...`. The ledger then
  shows no duplicate for a real one. We accept that; a miss understates the problem and the slowest-commands table still
  lists it.
- **Older state must still load.** All new fields are `omitempty` and zero-safe, and a test loads a saved run from
  before the change. A field that failed to decode would stop `resume`, so that test is the main guard.
- **The prompt grows.** Eight lines of checks sit in the first prompt's fixed prefix, which the worker-task-context
  change keeps cacheable, so the cost is a one-time cache write per run.
- **Lane overlap hides real time.** In a parallel group the buckets can exceed the window. The `Overlap` row says so
  instead of shrinking a bucket.

## TODO

### Phase 1: Record the time

Complexity: medium (new fields cross harness, runner, orchestrate, and the saved run record, and the delta rules must
match the existing token delta)

Risk: medium (a decode error would block `resume` of old runs, and the hosted path is covered mostly by fakes)

- [x] Add `ModelMS`, `CommandMS`, and `VerifyMS` to `orchestrate.Usage` and `ModelMS` and `CommandMS` to
      `harness.Usage`, with `Add`, `mergeLeafEntry`, `Record`, and `Empty` handling them and a recorder method that adds
      a gate's wall time from `lane.verifyAttempt`. Tests cover the rollup for run, phase, lane, and task scopes,
      in-flight windows, and loading a saved run from before the change. Docs: the `usage` field list in
      `docs/concepts/orchestrated-runs.md` and the `Time ledger` term in `GLOSSARY.md`.
- [x] Add the optional `harness.CommandLog` interface and an OpenCode implementation, fill `ModelMS` and `CommandMS` in
      the OpenCode ledger, read the new command tail in `roleAdapter.usage`, and fold it into `Run.Commands` with
      normalization, `Kind`, `Check`, and the 30-entry cap. Begin by capturing a real `opencode session export` as a
      test fixture; if it carries no timing, stop and write that in the handoff. Tests cover merge, cap, an exact check
      match, a quick-form non-match, a changed ledger id, and a read error. Docs: the hosted-usage paragraph of
      `docs/concepts/orchestrated-runs.md`, and the `Run.Commands` field in `docs/reference/run-state.md`.

### Phase 2: Show the time

Complexity: medium (one pure function feeds three renderers, and each renderer has its own layout and golden files)

Risk: medium (dashboard output is only partly covered by golden frames, and a wrong total would mislead)

- [x] Add `TimeLedger` with the rows, `Overlap`, duplicate work, and the split-unknown label, then write the
      `## Where the time went` section of `summary.md` only when the run recorded any ledger field. Tests cover a full
      run, a run with no split, an overlap, an old run's unchanged golden file, and a table that sums to the Duration.
      Docs: the summary paragraph of `docs/concepts/orchestrated-runs.md`.
- [x] Add the `Time` block to the dashboard's Usage view in the plain, wide, and hosted layouts, from the same function.
      Tests are golden frames with and without ledger data. Docs: the `u` paragraph of
      `docs/concepts/orchestrated-runs.md`.
- [x] Split `analyze`'s `Task time` worker figure into model, commands, and other for runs that recorded it, and leave
  the line alone for runs that did not. Tests cover a mixed set of runs. Docs: the `analyze` entry in
  `docs/reference/commands.md`.

### Phase 3: Point workers at the check the gate reuses

Complexity: low (one prompt builder with a clear pattern and a golden-style test)

Risk: low (a wrong line costs a worker some tokens, and the ledger measures whether it helped)

- [x] List every configured check with its exact command in `verifyHints` for per-turn prompts, capped at eight and
      skipping a check with no `run`, with the narrower-run line kept and the final worker's wording unchanged. Tests
      cover a config with and without `quick` forms, more than eight checks, and a check with no `run`. Docs: the worker
      prompt paragraph of `docs/concepts/orchestrated-runs.md`.

## Reviews

- [ ] Final review: claude@claude-sonnet-5-5 ||||||| f880300cc68113b0f1ee320264b6c5c22cfa322c =======
- `lane.verifyAttempt` adds the gate's wall time to `VerifyMS` through a new recorder method beside `RecordTurn`. The
  final gate and the resync gate run through the same function, so one call covers all three.
- A new optional interface `harness.CommandLog` returns a session's tool calls in order, each with its command text and
  duration. Only the shell tool counts. The runner remembers how many it has seen and passes the new tail to the lane,
  the way it remembers `counted` totals. OpenCode implements it from the same export it already reads. Claude and agy do
  not, so their turns show worker time unsplit.
- The recorder folds each new command into `Run.Commands` under the run lock. It merges by normalized text and keeps the
  30 slowest, so the record stays small for a long run.

A command's text is normalized before it is counted: a leading `cd <dir> &&` is dropped, anything from the first `|`,
`2>&1`, or `;` onward is cut, and runs of space collapse. That makes `go test -short ./... 2>&1 | tail -40` and
`go test -short ./...` one entry. The normalized text is then classified:

| Field | Rule |
| --- | --- |
| `Kind` | `test`, `build`, `lint`, or `other`, from the leading words of the text. A short fixed list, such as `go test` and `pytest` for test, `go build` and `make` for build, `golangci-lint`, `rumdl`, and `gofmt` for lint. |
| `Check` | The name of a configured check whose normalized `run` equals the text exactly, else empty. A check's `quick` form never matches, because a narrow run is the legitimate use. |

`Check` is what finds duplicate work. A command with a `Check` set was a full check the worker ran by hand.

### What is shown

The views compute the table from `Usage`, `Run.Commands`, and the run's gate rows, so there is one function and every
view agrees.

```mermaid
flowchart LR
  U[Usage at a scope] --> TL[TimeLedger: pure function]
  CMD[Run.Commands] --> TL
  CHK[gate rows: ran, reused] --> TL
  TL --> ROWS[buckets that sum to DurationMS]
  TL --> DUP[duplicate work: command, count, time, gate runs]
  ROWS --> SUM[summary.md]
  ROWS --> DASH[dashboard Usage view]
  ROWS --> AN[analyze task-time line]
```

`TimeLedger(usage, commands, checks)` lives in `orchestrate` next to `Usage` and returns:

| Row | From |
| --- | --- |
| Worker model | `ModelMS` on the `worker` role |
| Worker commands | `CommandMS` on the `worker` role |
| Worker other | worker `DurationMS` minus the two above, floored at zero. This is everything when the harness reports no split. |
| Gate checks | `VerifyMS` |
| Review | `DurationMS` summed over roles that start with `reviewer` |
| Other | total `DurationMS` minus every row above, floored at zero. It holds note turns, checkpoints, merges, and waiting. |

Rows therefore sum to the total unless parallel lanes overlap, where the sum can exceed it. Then `Other` is zero and the
function returns an `Overlap` row for the excess, so the table still adds up and says why. A zero row with no data is
hidden, and a run whose harness gave no split labels the worker row "Worker (split unknown)".

Duplicate work is a `Run.Commands` entry with a `Check` set, joined to that check's gate rows: "`go test -short ./...`:
18 worker runs, 14m; the gate ran `test` 9 times, 17m." The worker's command time is real; the point is that a pass
recorded through `good-vibes verify` would have been reused.

- **summary.md.** A `## Where the time went` section follows `## Totals`. It has the bucket table, then up to five
  slowest commands (`Command`, `Kind`, `Count`, `Time`), then one bullet per duplicate. The section appears only when
  the run recorded any ledger field, so older runs' summaries and their golden files stay as they are.
- **Dashboard.** The Usage view, which `u` toggles, gets a `Time` block above `Roles`: one line per row with the
  duration, a share, and a ten-cell bar. Buckets update when a turn or a gate finishes, so a turn in progress shows
  under its role's existing elapsed time and enters the buckets when it ends.
- **analyze.** The `Task time` line splits its worker figure into model, commands, and other when the runs recorded the
  split. Runs without one print the line as today.

### The prompt fix

`verifyHints` picks one example check, the first with a `quick` form, and shows `good-vibes verify <name>` for that one.
In `fix-command` that example was `markdown`, so a worker never saw `test` named and fell back to
`go test -short ./...`. The fix lists every check beside its command, so each raw command a worker might reach for has
its verify name next to it:

```text
Run a full check through the binary, never as the raw command. A pass is recorded, and the gate reuses it:
- `good-vibes verify test` runs `go test -short ./...`
- `good-vibes verify lint` runs `golangci-lint run ./...`
Use a raw command only for a narrower run: `go test ./internal/fix/`.
```

The list is capped at eight checks and skips a check with no `run`. The final worker keeps its `--exec` wording, because
the final gate always runs fresh. The ledger's duplicate rows measure whether the lines changed what workers do.

### Rejected options

- **A `Ledger` struct beside `Usage`.** It would copy the rollup rules for lanes, in-flight windows, and landing.
- **Parse the worker's pane log.** It is a truncated scrape with no timestamps.
- **Read `opencode.db` with SQLite.** The binary has no driver, and a driver changes how it builds and ships. If the
  export carries no timing, Phase 1's second task stops there; see Risks.
- **Intercept or rewrite the worker's shell commands.** It needs a hook in every harness, and a pass the binary did not
  record cannot be trusted.

### Terms

`GLOSSARY.md` gets one new term, `Time ledger`, in the task that adds the type. It does not reword `Usage`: the ledger's
fields sit on it but the term already says "active time", and no architecture edit is needed, because `orchestrate`
still owns usage and the views still read it through `runview`.
