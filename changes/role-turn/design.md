# Design: One module runs a role's turn and guards what it may change

## Context

All of this lives in `internal/orchestrate`. The harness adapter (`harness.Adapter`: `Name` and `Run`) is the port every
real harness and the test fakes implement. Nothing in this change crosses it.

**The turn core.** `lane.callHarness` (`lane.go`) is already shared. It opens the transcript, prepares the blocker
request path and appends the request section to the prompt, wires the narrator and streams, saves the step for a
non-reviewer turn, applies `implement.call_timeout`, records usage and role time, turns a run error or nonzero exit into
an error with a transcript hint, and reads a consumed request into `Result.Blocked` and `Result.BlockRequest`.

**Three wrappers around it.** Each builds a `harness.Request`, reads the session from `Cursor.Sessions`, sets
`ResumePending`, calls `callHarness`, then settles the blocker markers and saves the session:

| Wrapper | Callers | On a harness error | Guard after |
|---|---|---|---|
| `runWorker` (`lane.go`), through `workerAttempt` | task (`workerTurn`), note fix (`ensureTaskNote`), phase fix (`phaseFixTurn`), integration (`integrate.go`), final fix (`final.go`) | clear blocker, stop | `afterTurn(designBefore)`: `revertAgentTicks` and `restoreBranch` |
| `runCloseout` (`closeout.go`), through `closeoutTurn` | `closeoutAttempt`, twice at most | clear blocker; stop only on cancel, else return the error | `afterTurn`, then `guardCloseoutTree(preTree, path, content)` in `closeoutAttempt`; `resetCloseoutTree(preTree)` when the close-out fails |
| `runReviewers` (`lane.go`) | `review`, `reviewHandoff`, `finalReview`, `reaskDocVerdicts` | clear blocker, return `reviewer N: err` | the caller snapshots `worktree.Tree()` first and calls `checkReviewTree(preTree)` after |

**Blocker and pending rules.** `resumePending`, `clearBlocked`, `clearBlocker`, and `stopBlocked` (`lane.go`) have 14
call sites across the three wrappers and the close-out flow. Two places write the markers by hand: `endPhase` drops a
stale `worker` pending marker and its blocker unless `Step` is `close-out`, and `runner.beginPhase` (`run.go`) wipes
both. The rules, from `implement-blockers`:

- A blocked turn saves `Pending = role` when the prompt was delivered, drops a stale pending otherwise, saves the next
  `Blocker`, and stops with `blockedReason`.
- A successful unblocked turn clears both markers.
- A failed turn clears only the blocker, so a settle error never replays an in-flight prompt.

**Save order.** The `lane-recorder` ADR makes the lane recorder the only writer of a lane's record. A reviewer batch
saves its shared step once before its goroutines start (`runReviewers`), and `callHarness` skips its own step save for a
`reviewer` turn, because a save from each goroutine races the other reviewers' usage writes.

**Guards today run on success only.** `workerAttempt` returns before `afterTurn` when `runWorker` stops or fails, and
`review` returns before `checkReviewTree` when `runReviewers` fails or blocks. A tick or a reviewer edit made before a
block survives into the resume. `designBefore` is the design text the caller read, sometimes well before the turn, and
it is threaded through `workerAttempt` as a string.

**Out of scope, but next door.** The per-turn pre-check (`checkEnvironment`) runs in `workerAttempt` before the turn.
The no-change progress guard (`runRoundWorkStep` in `round.go`) compares two turns' worth of tree, across the round.
Both stay where they are.

```mermaid
flowchart TD
  subgraph callers
    WT[workerTurn, ensureTaskNote, phaseFixTurn, integrate, finalWorkerTurn] --> WA[workerAttempt]
    CA[closeoutAttempt] --> CT[closeoutTurn]
    RV[review, reviewHandoff, finalReview, reaskDocVerdicts]
  end
  WA --> RW[runWorker]
  WA --> AT[afterTurn: ticks, branch]
  CT --> RC[runCloseout]
  CT --> AT
  CA --> GC[guardCloseoutTree, resetCloseoutTree]
  RV -->|preTree by hand| RR[runReviewers]
  RV --> CR[checkReviewTree]
  RW --> CH[callHarness]
  RC --> CH
  RR --> CH
  RW --> BH[resumePending, clearBlocked, clearBlocker, stopBlocked]
  RC --> BH
  RR --> BH
  EP[endPhase] -.->|edits Pending, Blocker| CUR[(Cursor)]
  BP[beginPhase] -.->|wipes Pending, Blocker| CUR
  BH --> REC[lane recorder] --> CUR
```

## Approach

### The Turn module

Add `internal/orchestrate/turn.go`. Its interface is two methods on the lane and three policy values. Everything in the
table above moves behind it: request build, session read and write, `ResumePending`, the blocker outcome, the step save,
events, and the Turn guard. `callHarness` stays as its private core.

```go
// mayTouch is a turn's may-touch policy: what it may leave changed in the
// lane worktree. The Turn guard enforces it on every outcome.
type mayTouch struct {
	kind touchKind // touchWork, touchNothing, touchPath
	path string    // touchPath: the one file the turn may write
}

func mayTouchWork() mayTouch            // anything but TODO ticks and the branch
func mayTouchNothing() mayTouch         // reviewers
func mayTouchPath(path string) mayTouch // close-out

// turnSpec is one role turn.
type turnSpec struct {
	role       string // lane-local key: "worker", "reviewer-2"
	spec       Role   // harness and model, for usage and events
	agent      int    // 0 for the worker, 1..N for reviewers
	adapter    harness.Adapter
	prompt     string
	step       harness.Step
	sessionKey string // key in Cursor.Sessions
	logName    string
	detail     string // event detail
	stream     bool
	touch      mayTouch
	// batch marks a turn that runs beside others on one lane. The batch saves
	// the shared step once, before its goroutines start.
	batch bool
}

// turnResult is what the turn left: the harness result, the tree before it, and
// the turn's failure when it ran and failed.
type turnResult struct {
	harness.Result
	before string
	err    error
}

// takeTurn runs one turn. err is ErrStopped (blocked, guard stop, or a recorder
// stop) or a *turnFailure the caller may stop on or keep.
func (l *lane) takeTurn(ctx context.Context, spec turnSpec) (turnResult, error)

// takeTurns runs a batch in parallel. It returns every result, with a failed
// turn's error left in its result, and the first blocked role's stop after every
// finished turn is settled.
func (l *lane) takeTurns(ctx context.Context, specs []turnSpec) ([]turnResult, error)
```

`turnSpec` replaces the private `turn` struct in `session.go`. `reviewerTurn` keeps only what a reviewer adds (verdict
and prompt paths, `docsOnly`) and embeds a `turnSpec`. Reviewer requests keep `workerPermissions()` as today; the guard,
not the permission, is what holds a reviewer read-only.

### One turn

```mermaid
sequenceDiagram
  participant C as caller
  participant T as takeTurn
  participant G as Turn guard
  participant H as callHarness
  participant A as harness.Adapter
  participant R as lane recorder
  C->>T: turnSpec(role, prompt, step, touch)
  T->>G: snapshot (tree; design text for work)
  T->>R: started and session events
  T->>H: request with Session, ResumePending
  H->>R: save step
  H->>A: Run
  A-->>H: result
  H-->>T: result, blocked, or error
  T->>G: enforce touch on this outcome
  alt failed
    T->>R: clear blocker only
    T-->>C: turnFailure
  else blocked
    T->>R: save session, Pending, Blocker
    T->>R: Stop(blockedReason)
    T-->>C: ErrStopped
  else guard stop
    T-->>C: ErrStopped
  else ok
    T->>R: clear Pending and Blocker, save session
    T-->>C: turnResult
  end
```

The caller keeps one decision: what a `turnFailure` means. A worker attempt stops on it. A close-out attempt keeps it as
a failed close-out unless the context was canceled, which stops. A reviewer caller wraps it as `reviewer N` and stops.

### The Turn guard

The guard snapshots before the call and enforces the policy after it, on success, block, and failure alike.

| Policy | Snapshot | After the turn |
|---|---|---|
| `mayTouchWork` | `design.md` text and the lane's expected head (`store.head()`) | revert agent ticks, rewind a moved branch with a mixed reset, warn, continue |
| `mayTouchNothing` | worktree tree | reset to the tree; on an ok turn stop with today's reviewer message; on a block keep the blocked stop and warn |
| `mayTouchPath(p)` | worktree tree | keep `p` and reset every other path, warn, continue; on a failed turn reset everything, partial `p` included |

The work policy reads `design.md` itself right before the call. That retires the `designBefore` argument on
`workerAttempt` and `closeoutTurn`, and the window between a caller's read and the turn. `revertAgentTicks` and
`restoreBranch` move into the guard unchanged in behavior. `guardCloseoutTree` and `checkReviewTree` fold into the path
and nothing policies.

The path policy also covers ticks and a moved branch, because resetting to the tree undoes both and a branch move shows
up as a head change the guard rewinds the same way the work policy does. Close-out keeps one whole-flow rule:
`writeCloseout` resets to the first turn's `before` tree when the close-out finally fails, since that spans two turns.

```mermaid
stateDiagram-v2
  [*] --> snapshot
  snapshot --> called
  called --> ok
  called --> blocked
  called --> failed
  ok --> guarded
  blocked --> guarded
  failed --> guarded
  guarded --> result: ok, policy held or repaired
  guarded --> stopped: nothing policy found an edit on an ok turn
  guarded --> stopped: blocked, with the blocker reason
  guarded --> failure: failed, markers settled
```

### Reviewer batches

`takeTurns` keeps the `lane-recorder` save order and runs one guard for the batch, because parallel reviewers share one
tree and an edit cannot be pinned on one of them.

```mermaid
sequenceDiagram
  participant C as review caller
  participant B as takeTurns
  participant R as lane recorder
  participant H as callHarness (goroutine each)
  C->>B: specs, all mayTouchNothing
  B->>B: snapshot tree once
  B->>R: started and session events for each
  B->>R: save the shared step once
  par each reviewer
    B->>H: request (no step save)
  end
  B->>R: settle markers and sessions in index order
  B->>B: guard the batch once
  B-->>C: results, and the first blocked role's stop
```

Callers then archive verdict and prompt files and parse verdicts from the results, then emit the done events with the
verdict fields, as `runReviewers` does today after `wg.Wait`. A reviewer that finished beside a blocked one still gets
its verdict archived and its markers cleared. `review`, `reviewHandoff`, `finalReview`, and `reaskDocVerdicts` drop
their hand-taken `preTree`. `finalReview` today guards once after its re-ask; after this change each batch guards
itself, which is the same check or stricter.

### One owner for the markers

The blocker helpers become private to `turn.go`. The two hand edits call it too:

- `endPhase`'s legacy branch calls `l.abandonTurn("worker")`, which keeps today's rule: it drops a stale worker pending
  marker and its blocker unless the step is `close-out`.
- `runner.beginPhase` calls the same marker reset on the run lane instead of writing `Pending` and `Blocker` itself.

After this, a search for `.Pending` and `.Blocker` writes outside `turn.go`, `state.go`, and read models finds none.

### Rejected options

- **Extract only the shared request build.** The bugs live in the blocker outcome and the guards, which would stay in
  every caller.
- **A Turn type per role.** Worker, close-out, and reviewer differ in two things: what a failure means and what they may
  touch. A policy value and a returned failure carry both.
- **Guard inside the harness adapter.** The guard needs the design, the branch, and the recorder. Every adapter would
  repeat it, and the fake would need it too.
- **One guard per reviewer.** Parallel reviewers share a worktree, so per-reviewer snapshots would blame the wrong one.

## Verification

New `turn_internal_test.go` builds the smallest lane, as `usageLane` does in `usage_result_internal_test.go`, on a temp
git worktree, and drives `takeTurn` and `takeTurns` with a few-line fake adapter. No full run, no `startBlockedRun`.

- **Blocked, resumed, cleared.** A turn whose adapter writes a block request saves `Pending` and `Blocker` and stops
  with the question. A second turn on the same lane sends `ResumePending: true` and the saved session. When it succeeds,
  both markers are gone.
- **Blocked before the prompt.** `Prompted: false` leaves no `Pending` and drops a stale one.
- **Failure keeps pending.** A nonzero exit after a resume clears `Blocker`, keeps `Pending`, and returns a
  `turnFailure` without stopping.
- **Worker policy.** A turn that ticks a TODO box and commits is reverted to the old ticks and the old head, and its
  file edits stay. The same turn that then blocks is reverted too.
- **Reviewer policy.** A reviewer edit is reset and the turn stops with the reviewer message. A reviewer that edits and
  blocks is reset and stops with the blocker reason.
- **Close-out policy.** A close-out that writes `closeout.md` and a stray file keeps only `closeout.md`. A failed
  close-out leaves the tree as it was before the turn.
- **Batch order.** A three-reviewer batch saves the step once before any adapter runs. One blocked reviewer stops the
  batch with that role, and the other two have verdict files archived and markers cleared. The batch test runs under
  `go test -race`.
- **Regression net.** The existing run, resume, blocker, close-out, round-trace, and final-gate tests in `run_test.go`,
  `resume_test.go`, `blocker_test.go`, and `closeout_test.go` pass unchanged, apart from tests that asserted a guard was
  skipped on a blocked turn.
- Standard: `go test -race ./internal/orchestrate/...`, `go test -short ./...`, `golangci-lint run ./...`, and
  `good-vibes docs lint`.

## Risks

- **A wrong reset loses work.** If the path or nothing policy snapshots at the wrong moment, a reset could drop worker
  edits made before the turn. Tests pin the snapshot to the turn's start, and a reviewer reset test checks that the
  worker's uncommitted edit survives.
- **A replayed or dropped prompt.** Moving the marker rules can break the exactly-once resume. The blocked, resumed, and
  failed tests check each marker transition, and the existing resume tests stay.
- **Save races.** A save from a reviewer goroutine would race usage writes. `takeTurns` saves once before the
  goroutines, and the batch test runs under the race detector.
- **Guards on blocked turns are new.** A blocked worker's ticks are now reverted before the resume. That is the intended
  fix; a test that relied on the old order would fail loudly and the handoff notes it.
- **Merge friction with `checkpoint-writer`.** Both changes reshape `lane.go`. The `depends_on` entry makes this change
  start after that one closes.

## TODO

### Phase 1: One Turn module for single turns

Complexity: high (exactly-once pending rules, guards on every outcome, and git tree snapshots must hold together)

Risk: high (a wrong reset drops worker edits and a wrong marker replays a prompt, in persistent run state and git)

- [x] Add `turn.go` with `mayTouch`, `turnSpec`, `turnResult`, `turnFailure`, and `takeTurn`, owning the request,
      session, `ResumePending`, step save, events, blocker outcome, and the Turn guard for the work and path policies.
      Move `resumePending`, `clearBlocked`, `clearBlocker`, `stopBlocked`, `revertAgentTicks`, and `restoreBranch` in as
      private helpers. Make `workerAttempt` call `takeTurn` with `mayTouchWork`, drop its `designBefore` argument and
      `runWorker` and `afterTurn`, and update its five callers. Add `turn_internal_test.go` covering blocked, resumed,
      cleared; blocked before the prompt; failure keeping pending; and the worker policy on an ok and a blocked turn.
      Docs: in `docs/concepts/orchestrated-runs.md`, say under "What the binary owns" that the binary undoes ticks and
      branch moves after every worker turn, blocked or not. Add **Turn guard** and **May-touch policy** to `GLOSSARY.md`
      after **Turn**.
- [x] Make the close-out turn one `takeTurn` call with `mayTouchPath(closeout.md)`: remove `runCloseout`,
      `closeoutTurn`, and `guardCloseoutTree`, keep the stop-on-cancel rule in `closeoutAttempt`, and reset to the first
      turn's `before` tree when the close-out fails. Test a stray file kept out and a failed close-out leaving the tree
      clean, and keep `closeout_test.go` passing. Docs: the close-out paragraph in `docs/concepts/orchestrated-runs.md`
      names the path policy and that it also holds on a blocked turn.

### Phase 2: Reviewer batches and the last marker writes

Complexity: high (parallel reviewer goroutines must keep the recorder's save-once order and settle markers in order)

Risk: high (a wrong batch snapshot resets the worker's tree, and a marker slip replays or drops a reviewer prompt)

- [x] Add `takeTurns` with one snapshot and one `mayTouchNothing` guard per batch, the step saved once before the
      goroutines, and markers and sessions settled in index order. Make `runReviewers` build specs, call `takeTurns`,
      and only archive and parse verdicts and send done events. Remove `checkReviewTree` and the hand-taken `preTree` in
      `review`, `reviewHandoff`, `finalReview`, and `reaskDocVerdicts`, and fold `turn` and `reviewerTurn` in
      `session.go` onto `turnSpec`. Test a reviewer edit reset and stopped, an edit plus a block, a batch with one
      blocked reviewer, and the save-once order under `-race`. Docs: the reviewer paragraph under "What the binary owns"
      and the final-gate reviewer sentence in `docs/concepts/orchestrated-runs.md` say the reset runs after every
      reviewer batch, blocked or not.
- [x] Route the last marker writes through `turn.go`: `endPhase`'s legacy worker branch calls `abandonTurn`, and
      `runner.beginPhase` calls the marker reset. Test the legacy handoff resume and the close-out exception, and check
      the "Pending and blocker" section of `docs/reference/run-state.md` still matches the rules, rewriting any sentence
      that no longer does.

## Reviews

- [x] Final review: claude@claude-opus-5-5
