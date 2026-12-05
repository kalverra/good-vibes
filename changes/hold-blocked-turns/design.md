# Design: Wait on a blocked turn instead of stopping the run

## Context

Every role turn runs through the Turn module (`internal/orchestrate/turn.go`). `takeTurn` runs one worker or close-out
turn; `takeTurns` runs a reviewer batch in parallel. Both call `runTurn`, which builds a `harness.Request` and calls
`callHarness` (`lane.go`). `callHarness` applies `implement.call_timeout`, records usage and role duration, turns a
nonzero exit into an error, and reads the turn's block request file into `Result.BlockRequest`.

A blocked result has two sources:

- **Hosted.** The Herdr runner's `roleAdapter` (`internal/runner/runner.go`) returns `blocked(prompted)` when Herdr
  reports the agent `blocked`: before the prompt (`Prompted` false), after it, or while settling (`Prompted` true).
  `settleBeforePrompt` is the odd one out: it returns an error, not a blocked result, when an earlier turn is still
  blocked.
- **Request file.** Any harness may write the turn's request file. `callHarness` marks the result blocked even when a
  headless harness exited cleanly. A hosted agent that writes one is idle in a live pane.

On a blocked result, `stopBlocked` saves `Pending` (only when prompted) and the `Blocker` on the lane's `Cursor`, then
calls `recorder.Stop`, which halts the run. In a group, `isHalted` stops each sibling lane at its next task. Resume
reloads the run, and `runTurn` passes `ResumePending`; `roleAdapter.Run` then calls `resume`, which settles the
in-flight turn instead of sending the prompt again. That exactly-once rule is what a hold must keep.

Two other stops matter here. `checkEnvironment` stops the run when an `each_turn` pre-check fails before a worker turn.
Any `runErr` or nonzero exit becomes a `turnFailure`, and the caller stops on it; nothing tells a rate limit from a real
failure.

```mermaid
flowchart TD
  TT[takeTurn / takeTurns] --> RT[runTurn]
  RT --> CH[callHarness]
  CH --> AD{adapter}
  AD -->|headless| EXEC[harness process]
  AD -->|hosted| RA[runner.roleAdapter]
  RA -->|Herdr status blocked| BL[Result.Blocked]
  CH -->|request file| BL
  CH -->|error or exit != 0| TF[turnFailure]
  BL --> SB[stopBlocked: save Pending, Blocker]
  SB --> STOP[recorder.Stop -> halt run]
  TF --> STOP
  ENV[checkEnvironment: each_turn pre-check] -->|fail| STOP
```

Constraints:

- The lane recorder is the only writer of the run record. A hold saves through it like any other change.
- The run keeps its lock and `running` status while it holds. A display already reloads on every save.
- `runner` changes where a turn runs, never what runs. Herdr stays optional: a headless run never holds on a dialog.
- The Herdr panel only reads the feed. It may notify and open an agent, but it never mutates a run.

## Approach

### One hold record

A hold is a lane waiting in place, before a deadline, for something a person or a pause can clear. The cursor saves it
beside `Pending` and `Blocker`, so a view knows the run is waiting and not stopped, and a crash mid-hold leaves the same
markers a stop leaves today.

```go
// Hold is a lane waiting in place. Status stays running; a hold that times out
// becomes a stop with the same Blocker and Pending.
type Hold struct {
    Kind  string    `json:"kind"`          // blocked, question, pre-check, retry
    Since time.Time `json:"since"`
    Until time.Time `json:"until"`
    Try   int       `json:"try,omitempty"` // retry: the try about to run
    Of    int       `json:"of,omitempty"`  // retry: max tries
}

type Cursor struct {
    // ...
    Hold *Hold `json:"hold,omitempty"`
}
```

Phase 1 defines all four kinds, so the views in Phase 4 can word each one without waiting on Phase 2 or 3. A loaded run
whose process is gone keeps its `Hold`, but resume clears it on load, so the next save never carries a stale deadline.

### Classify, then hold, retry, or stop

```mermaid
flowchart TD
  OUT[turn outcome] --> B{blocked?}
  B -->|hosted, Herdr blocked| H1[hold: blocked]
  B -->|hosted, request file| H2[hold: question]
  B -->|headless, request file| STOP[stopBlocked, as today]
  OUT --> F{failed?}
  F -->|Pending set for role| STOP2[stop, as today]
  F -->|call_timeout| STOP2
  F -->|matches retry pattern, tries left| R[retry after backoff]
  F -->|otherwise| STOP2
  PRE[each_turn pre-check fails] --> H3[hold: pre-check]
  H1 & H2 & H3 -->|cleared| CONT[continue the same turn]
  H1 & H2 & H3 -->|deadline, ctx done, or run halted| STOP3[stop with saved Blocker]
  R -->|tries spent| STOP2
  classDef new stroke-width:3px
  class H1,H2,H3,R new
```

The classifier is code in `orchestrate`, next to `stopBlocked`. It reads only what the run already has: whether the
adapter can hold (`harness.Holder`), whether a request file was read, the failure's error text and transcript tail, and
the role's `Pending` marker. `implement.wait.timeout = "0"` turns every hold back into today's stop.

### Holding a hosted turn

The runner's `roleAdapter` gains one optional interface. `orchestrate` checks for it with a type assertion, the same way
it uses `harness.Starter`; a headless adapter never implements it.

```go
// Holder is an adapter whose agent lives in a pane a person can answer.
type Holder interface {
    // Unblocked waits until the agent no longer reports blocked, or ctx ends.
    Unblocked(ctx context.Context) error
    // Answered waits for the agent to take and settle a new turn after it
    // asked a question, and returns that turn's result. Phase 2.
    Answered(ctx context.Context, req Request) (Result, error)
}
```

`takeTurn` replaces its blocked branch with `holdBlocked`. It saves the markers exactly as `stopBlocked` does, without
the stop, and adds the `Hold`. It then waits on `Unblocked` under a context that ends at the hold deadline, at the run
deadline, or when `isHalted` turns true. Once the agent is free, it runs the turn again through `runTurn`. The saved
`Pending` sets `ResumePending`, so `roleAdapter.resume` settles a prompted turn, and a turn blocked before its prompt
sends it once. A turn that blocks again stays in the same hold under the same deadline.

```mermaid
sequenceDiagram
  participant L as lane.takeTurn
  participant R as recorder
  participant A as runner.roleAdapter
  participant H as Herdr
  participant P as person
  L->>A: Run(req)
  A->>H: prompt, settle
  H-->>A: status blocked (permission dialog)
  A-->>L: Result{Blocked, Prompted}
  L->>R: save Pending, Blocker, Hold{blocked, until}
  L->>A: Unblocked(ctx until deadline)
  P->>H: answers the dialog in the pane
  H-->>A: status working, then idle
  A-->>L: nil
  L->>A: Run(req, ResumePending)
  A->>H: settle the same turn (no prompt)
  A-->>L: Result{settled}
  L->>R: clear Pending, Blocker, Hold
  Note over L: turn guard, then the usual verify and review
```

`settleBeforePrompt` returns `blocked(false)` instead of its "still blocked; answer it, then resume" error, so that case
can be held too.

The Turn guard runs once, after the held turn settles, against the snapshot taken before the first call. A hold that
ends in a stop still runs the guard first, as `takeTurn` does today. The wall time spent waiting on a person is not
added to the role's duration; only the turn calls are.

`takeTurns` lets every reviewer in the batch finish, then holds the blocked ones one at a time, in index order. Each
reviewer's result replaces its slot before the batch settles its markers and runs `resetNothing`. A held reviewer is
re-run with `spec.batch` set, so the batch's shared step is not saved again.

### Holding a hosted question

A hosted agent that writes a request file is idle in its pane, with the question on screen. The person answers by typing
in that pane. `Answered` records the agent's turn counter when the request is read, waits for the counter to move or for
a `working` status, and then settles the new turn through the same `settle` guard a normal turn uses. It returns that
turn's transcript and usage. `callHarness` then reads the request path again: a new request keeps the hold, and none
ends it. A headless request still stops at once, because no live session can take an answer.

### Holding a failed pre-check

`checkEnvironment` saves a `Blocker` for `worker` with the failing check's message as the question and its remedy, plus
a `Hold{pre-check}`. It runs the `each_turn` checks again every `implement.wait.poll` (default `30s`) until they pass,
the deadline passes, or the run halts. The worker turn has not started, so no `Pending` is set and nothing can double
send. A pass clears both markers, and the turn runs.

### Retrying a transient failure

`takeTurn` and `takeTurns` retry a failed turn when every one of these holds:

- the role has no `Pending` marker, since an in-flight hosted turn is never re-sent;
- the failure was not a `call_timeout`, which more likely means a hang than a hiccup;
- the error text or the last 40 lines of the turn transcript match one of `implement.retry.patterns`;
- tries remain under `implement.retry.max_tries`.

Between tries the lane saves `Hold{retry, try, of, until}` and sleeps `implement.retry.backoff`, doubled each try. Each
try reuses the session the failed result named and appends to the same transcript after a `--- retry n/m ---` line, so
the transcript hint stays true. The Turn guard runs after each try, as it does after any failed turn. Retries do not
spend verify, round, or no-change budgets.

### Config

```toml
[implement.wait]
timeout = "30m"   # longest a lane holds on one blocker; "0" stops at once, as before
poll = "30s"      # how often a pre-check hold re-runs its checks

[implement.retry]
max_tries = 3
backoff = "20s"   # doubles each try
patterns = ["rate limit", "rate_limit", "429", "overloaded", "529", "503", "ECONNRESET", "connection reset"]
```

The run reads all five values from config when it starts, as it reads `implement.call_timeout`, and
`config show --origin` names their source.

### Views

`runview` resolves the hold beside the blocker it already resolves. Its `Blocker` gains `Hold` (kind, since, until,
try), and the run view gains `Holding` when any lane holds. A hold changes only the wording and the recovery action:

| State | Heading | Recovery |
| --- | --- | --- |
| Hold `blocked` or `question` | `<role> needs you · waiting 2m, gives up at 16:40` | Open the agent; the run continues by itself |
| Hold `pre-check` | `pre-check <name> failed · rechecking, gives up at 16:40` | the remedy |
| Hold `retry` | `<role> hit <pattern> · retry 2/3 at 16:21` | none |
| Stopped with blocker, or a hold past `Until` | unchanged | Open, then Resume |

`status`, `watch`, `report`, the dashboard, and the feed all render from that one view. The feed adds `hold` to the run
and lane blockers. The Herdr panel shows its banner during a hold with **Open** and the deadline, and no **Resume**. It
raises one `notify` per hold, keyed by run, lane, role, and `since`, so a poll never notifies twice. To stop instead of
waiting, a person interrupts the run in its own terminal; the saved markers make that a normal stop.

### Rejected options

- **Hold inside the runner.** The runner would wait without touching the run record, so views would see a running turn,
  not a person needed, and a group halt could not end the wait. The hold belongs to the lane.
- **Re-prompt after a hold.** Sending the prompt again after `Unblocked` would double a prompted turn. Re-running
  through `ResumePending` reuses the one path that already settles exactly once.
- **Retry every failure.** A real failure would spend three turns before stopping. Patterns keep retries to errors the
  harness says are temporary, and a person can widen them in config.
- **A new `waiting` run status.** Every view, the feed, the run lock, and resume key on `running` and `stopped`. A hold
  record on the cursor adds the detail without a third status every reader must learn.

## Verification

`go test -race ./...`, `golangci-lint run`, and the docs checks (`good-vibes docs lint`, `docs generate --check`,
`docs names`, `docs fences`).

Behavior the tests must pin:

- A fake `Holder` that blocks after the prompt, then clears: the lane saves `Pending`, `Blocker`, and `Hold`, settles
  the same turn with `ResumePending`, sends exactly one prompt, clears all three markers, and continues to verify.
- The same agent blocked before its prompt: after clearing, the prompt is sent once, and `Pending` was never set.
- A hold that passes its deadline: the run stops with the same stop reason, `Pending`, and `Blocker` today's stop saves.
  Resume settles the turn. `implement.wait.timeout = "0"` gives today's stop with no `Hold` saved.
- A hold that blocks again after clearing stays under its first deadline.
- A canceled context and a run deadline each end a hold as a stop with markers saved.
- In a two-lane group, one lane holding lets the other finish its task and its next one. A sibling's stop ends the hold
  as a halt.
- A reviewer batch with one blocked reviewer: the other verdicts are kept, the held reviewer's verdict is read after it
  settles, and a reviewer edit during the hold is still reset.
- `settleBeforePrompt` on a blocked agent returns a held block, not an error.
- A hosted request file: `Answered` returns after the turn counter moves and the agent settles; a second request keeps
  the hold; a headless request still stops.
- A pre-check that fails twice and then passes: one `Blocker` and `Hold` saved, checks re-run on `poll`, the worker turn
  then runs once.
- Retry: a headless fake that exits with "429" twice and then succeeds gives one approved task, two `--- retry ---`
  lines, and no spent verify budget. A non-matching error, a `call_timeout`, and a role with `Pending` each stop on the
  first failure. Spent tries stop with the last error.
- Views: `runview` golden files for each hold kind and a stopped blocker; the feed's `hold` field; panel tests for the
  banner without **Resume** and a single notification across repeated feed polls.
- A crashed run with a saved `Hold` resumes, clears the hold on load, and settles the pending turn.

Manual pass in Herdr, both desktop and multiplexer:

1. Start a hosted worker and make it read a path outside the worktree, which raises a permission dialog. Confirm the
   panel banner shows **Open** and a deadline with no **Resume**, one notification arrives, and answering the dialog
   continues the run with no new prompt in the pane.
2. Leave the dialog unanswered with `implement.wait.timeout = "2m"`. Confirm the run stops and **Resume** settles the
   same turn.
3. Have a hosted reviewer write a request file. Answer it in the pane and confirm the review verdict is read.

## Risks

- **Double prompt.** If the hold re-runs a prompted turn without `ResumePending`, the agent receives the prompt twice.
  The fake-holder tests count prompts; the manual pass checks the pane.
- **Hang.** A hold that ignores its deadline, the run deadline, or a group halt leaves a run holding forever with its
  lock. Every wait takes one context that combines all three, and tests cover each exit.
- **Wrong turn settled after a question.** `Answered` could take the question turn itself as the answer. It waits for
  the turn counter to move past the one recorded when the request was read; a test pins that.
- **Retry hides a real failure.** A broad pattern such as `503` might match ordinary output. Patterns match only the
  error and the transcript tail, retries are bounded, and each try is logged in the transcript and the views.
- **Panel drift.** The banner may still offer **Resume** during a hold, or notify on every poll. Panel tests pin both;
  the manual pass confirms in the real app.
- **Stale hold after a crash.** A dead process leaves `Hold` with `running` status, and no view checks for a live
  process. Views word a hold past its `Until` as stopped and offer **Resume**, and resume clears the hold on load.

## TODO

### Phase 1: Hold a hosted turn blocked on a dialog

Complexity: high (the worker must keep the exactly-once resume path, the Turn guard order, and group halts intact while
moving a stop into a wait loop across `orchestrate` and `runner`)

Risk: high (a mistake doubles a live prompt or hangs a run holding its lock; fakes cover the loop, but real Herdr
dialogs need a manual pass)

- [x] Hold a blocked hosted worker turn: add `Hold` to the cursor with all four kinds, `implement.wait.timeout` to
      config, and `harness.Holder` with `Unblocked` on the runner's `roleAdapter`. Replace `takeTurn`'s blocked branch
      with `holdBlocked`, which saves the markers, waits until the agent clears, the deadline passes, the run deadline
      passes, or the run halts, and then re-runs the turn through `ResumePending`. Make `settleBeforePrompt` return a
      held block. Clear a stale `Hold` on resume. Update `docs/reference/run-state.md` (the hold record) and the blocked
      paragraph in `docs/concepts/orchestrated-runs.md`. Add **Hold** to `GLOSSARY.md`. Amend `ARCHITECTURE.md`: the
      orchestration paragraph now says a blocked turn is classified and held or stopped, and the Herdr integration
      diagram shows a hold reaching the panel as well as a stop.
- [x] Hold blocked reviewers and parallel lanes: `takeTurns` holds each blocked reviewer in index order after the batch
      finishes and folds its result back before settling markers and `resetNothing`. A holding group lane leaves
      siblings running, and a sibling's stop ends the hold as a halt. Update the parallel-group paragraph in
      `docs/concepts/orchestrated-runs.md`.

### Phase 2: Hold a hosted question and a failed pre-check

Complexity: high (`Answered` must tell the question turn from the answer turn by Herdr's turn counter and reuse the
settle guard, and the pre-check hold must save a blocker with no turn in flight)

Risk: high (a wrong settle reads the wrong verdict or skips a turn; it touches persisted markers and live Herdr panes,
covered by fakes and one manual pass)

- [x] Hold a hosted agent's request file: add `Answered` to the runner's `Holder`, and have `takeTurn` and `takeTurns`
  hold a hosted request as `question` until the agent settles a new turn, reading the request path again after each
  answer. A headless request still stops. Update the blocker section of `docs/reference/run-state.md`.
- [x] Hold a failed `each_turn` pre-check: `checkEnvironment` saves a worker `Blocker` with the check's message and
      remedy and a `pre-check` hold, re-runs the checks every `implement.wait.poll` until they pass or the hold ends,
      and then runs the turn. Add `implement.wait.poll` to config, and update the pre-check section of
      `docs/concepts/orchestrated-runs.md`.

### Phase 3: Retry transient harness failures

Parallel: surfaces

Complexity: medium (a bounded retry loop in the Turn module, with clear exclusions for pending turns and timeouts)

Risk: medium (a bad pattern spends extra turns or hides a failure, but tries are bounded and headless fakes cover each
exclusion)

- [x] Retry a failed turn that matches `implement.retry.patterns`, has no `Pending`, and did not time out, in both
      `takeTurn` and `takeTurns`. Save a `retry` hold between tries, back off with doubling, reuse the failed result's
      session, and append `--- retry n/m ---` to the transcript. Retries spend no verify, round, or no-change budget.
      Add `implement.retry` to config, and add retries to "Stopping and observing" in
      `docs/concepts/orchestrated-runs.md` and to `docs/reference/config.md`.

### Phase 4: Show holds in every view

Parallel: surfaces

Complexity: medium (one read-model field fans out to status, watch, report, dashboard, feed, and the panel, which must
stay worded alike)

Risk: medium (wording and panel behavior are covered by golden files and mod tests, but the real banner and notification
need a manual look)

- [x] Resolve the hold in `runview` beside the blocker, carry it into `status`, `watch`, `report`, the dashboard, and
      the feed's `hold` field, and word each kind as the design's table does. Update `docs/reference/run-state.md` and
      the feed testdata.
- [x] Show the panel banner during a hold with **Open** and the deadline and no **Resume**, and raise one `notify` per
  hold. Update `docs/guides/herdr.md`.

## Reviews

- [x] Final review: claude@claude-opus-5-5
