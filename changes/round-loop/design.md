# Design: One round loop for tasks, phase reviews, integration, and the final gate

## Context

All four loops live in `internal/orchestrate` and run on the run lane or a group lane (`lane`, `lane.go`).

| Loop | Entry | Round counter | Budgets | Fail limit | Saved stage |
|---|---|---|---|---|---|
| Task | `lane.task` (`lane.go:481`) | `Cursor.Round`, starts at 1 | `Cursor.Budgets` | `implement.verify.max_fails` | none: always resumes at the worker turn |
| Phase review | `lane.reviewPhase` (`lane.go:829`) + `phaseFixTurn` (`:909`) | `Cursor.Round`, starts at 1 | `Cursor.Budgets` | `implement.verify.max_fails` | `Cursor.PhaseReview`: true means the fix turn is next |
| Integration | `runner.integrateGroup` (`integrate.go:200`) | `GroupState.Round`, starts at 0 | `GroupState.Budgets` via `l.budget` | `implement.verify.max_fails` | `GroupState.Integrating` + `Problem` (set before the loop) |
| Final gate | `runner.finalGate` (`final.go:30`) + three step funcs | `GateState.Round`, starts at 0 | `GateState.Budgets` via `l.budget` | `final.verify.max_fails` via `l.failsLimit` | `GateState.Stage`: verify, fix, review, approved |

Shared pieces they call today:

- `Budgets` (`state.go:116`): `nextGateAttempt`, `nextReviewRound`, `clearGateFailures`, `resetGateFailures`. `Cursor`,
  `GroupState`, and `GateState` each wrap `nextReviewRound` to also bump their `Round`.
- `lane.gateBudgetStop` (`lane.go:685`) reads `l.budgets()` and `l.maxVerifyFails()`, which return the override fields
  `l.budget` and `l.failsLimit` when a caller set them, else the cursor and config.
- `lane.observe` (`lane.go:311`) stamps every event with `l.budgets().Attempt`, `VerifyFails`, and `l.maxVerifyFails()`.
  That is why integration and the final gate must set the overrides before any step emits an event.
- `lane.runVerify` (`lane.go:1782`) names the log from the cursor, unless `l.verifyName` is set; only integration sets
  it. The final gate skips `runVerify` and calls `verifyCommands` with its own config, rows, and no check store.
- `lane.failAttempt` (`lane.go:743`) writes the lane's feedback file and sends `EventFeedback`. Approval removes the
  file in three places (`lane.go:806`, `:963`, `integrate.go:329`). The final gate writes no file: it keeps the failure
  in `GateState.Verify` and the issues in `GateState.Issues`, and its fix turn clears both.
- Resume (`run.go:512-528`, `group.go:208`) resets every round counter and calls `resetGateFailures`, which keeps the
  attempt so logs are not overwritten.

```mermaid
flowchart TD
  subgraph lane
    OV[l.budget / l.failsLimit / l.verifyName]
    GBS[gateBudgetStop]
    OBS[observe]
    RV[runVerify]
    FA[failAttempt]
  end
  TASK[task] --> GBS & RV & FA
  PR[reviewPhase / phaseFixTurn] --> GBS & RV & FA
  INT[integrateGroup] -- sets --> OV
  INT --> GBS & RV & FA
  FIN[finalGate] -- sets --> OV
  FIN --> GBS
  FIN --> VC[verifyCommands]
  OV -.-> GBS & OBS & RV
  linkStyle 6,10 stroke:#dc2626
```

Invariants this change must keep:

- Stop reasons, report lines, event fields, verify and worker log names, feedback file contents, and every field written
  to `state.json` stay byte-for-byte the same for the same run.
- A gate failure spends an attempt and a failure; a reviewer rejection spends a round and an attempt and clears the
  failure series. Three identical failures in a row stop the loop (`repeatsLimit`).
- A resume starts each loop at its saved point with a fresh round and failure budget.

## Approach

### The round loop

A new file `internal/orchestrate/round.go` holds one module: `runRounds(ctx, l *lane, spec roundSpec) error`. The spec
is the interface; the loop is the implementation.

```go
type roundStage int

const (
	stageWork roundStage = iota
	stageVerify
	stageReview
	stageApproved
)

type roundSpec struct {
	label     string // gate budget label: "task 3", "phase 2", `group "g"`, "the final gate"
	roundsMsg string // after "max rounds (N) reached ": "for task 3: …", `integrating group "g"`, "in the final gate"
	round     *int
	maxRounds int
	budgets   *Budgets
	maxFails  int
	stage     stageStore   // where the loop keeps its stage between passes
	feedback  feedbackSink // where failures and issues go for the next worker turn
	save      func() error
	msgs      roundMessages // verify-failed and issues report lines

	begin   func() error                                  // optional, at the top of each work pass
	work    func(ctx context.Context) error               // worker turn, with any caller checks after it
	verify  func(ctx context.Context) gate.Result         // nil skips verify (final gate with no commands)
	passed  func(gate.Result) error                       // optional, after a passing verify (phase fix checkpoint)
	review  func(ctx context.Context, v gate.Result) (reviewOutcome, error) // nil means no review
	approve func(ctx context.Context, v gate.Result) error
	nextRound func()                                      // Cursor, GroupState, or GateState nextReviewRound
}

type reviewOutcome struct {
	verdicts []Verdict
	issues   []string // verdict issues plus any guard issues the caller adds
}
```

`round`, `budgets`, and `nextRound` point at the caller's saved state, so counters keep their own start values (1 for a
cursor, 0 for a group or gate) and the loop compares `*round > maxRounds` the same way for all four.

```mermaid
stateDiagram-v2
  [*] --> Check: entry stage from stageStore
  Check --> Stop: ctx done / *round > maxRounds / VerifyFails > maxFails / Repeats >= 3
  Check --> Work: stage = work
  Check --> Verify: stage = verify
  Check --> Review: stage = review
  Work --> Verify: work ok, feedback.consumed()
  Verify --> Work: fail: feedback.verifyFailed, nextGateAttempt, save
  Verify --> Review: pass: clearGateFailures, passed(), save if stage persists
  Review --> Work: issues: feedback.issues, nextRound, save
  Review --> Approved: no issues: approve(), feedback.approved()
  Approved --> [*]
```

The budget and round checks run on entry and before every work pass. That matches today: a round or failure count only
changes on the way back to work, and on entry every caller's counters are fresh or reset by resume. The loop also checks
`ctx` before every stage, as the four copies do.

### Two seams with two adapters each

```mermaid
flowchart LR
  RL[[runRounds]] --> SS{{stageStore}}
  SS --> LOCAL[localStage: in memory, starts at a given stage]
  SS --> GATE[gateStage: GateState.Stage strings]
  RL --> FS{{feedbackSink}}
  FS --> FILE[fileFeedback: lane feedback file + EventFeedback]
  FS --> REC[gateFeedback: GateState.Verify / Issues]
```

- `stageStore` has `get() roundStage` and `set(roundStage)`. `localStage` serves the task (starts at work), integration
  (starts at work), and phase review (starts at review, or at work when `Cursor.PhaseReview` is set; its `set` writes
  `PhaseReview = stage != stageReview` so the saved field means what it does today). `gateStage` maps
  verify/fix/review/approved onto `GateState.Stage`, so a stopped final gate resumes at its saved stage.
- `feedbackSink` has `verifyFailed(label, v, repeated)`, `issues(label, v, outcome)`, `consumed()`, and `approved()`.
  `fileFeedback` calls today's `failAttempt` and removes the file on approval; `consumed` does nothing. `gateFeedback`
  sets `GateState.Verify` to `v.Feedback(0)` or `GateState.Issues` to the outcome's issues, and `consumed` clears both
  after the fix turn, as `finalFixStep` does today.

### The active budget

The loop sets `l.active = &spec` on entry and clears it on return. `l.budgets()` and `l.maxVerifyFails()` read
`l.active` first and fall back to the cursor and config, so events sent during integration or the final gate carry the
same numbers as today. `l.budget`, `l.failsLimit`, and `l.verifyName` go away; only `runRounds` writes `l.active`.

`runVerify` takes the log name as a parameter. The task and phase callers pass `verifyLogName(...)` as today;
integration passes `verify-integrate-<group>-a<n>.log` directly.

### How each caller maps onto the spec

```mermaid
sequenceDiagram
  participant C as caller
  participant RL as runRounds
  participant L as lane
  C->>RL: spec (label, counters, steps, sinks)
  RL->>L: l.active = spec
  loop until approved or stopped
    RL->>RL: check ctx, rounds, gate budget
    RL->>C: begin(), work(ctx)
    RL->>C: verify(ctx)
    RL->>C: review(ctx, v)
  end
  RL->>C: approve(ctx, v)
  RL->>L: l.active = nil
```

- **Task.** The docs-none shortcut and the task-text check stay in `lane.task` before the loop. `work` runs
  `workerTurn`, `warmAhead`, `checkTaskText`, and `ensureTaskNote`. `review` is nil unless `reviewsPerTask`. `approve`
  is today's `approve`.
- **Phase review.** Starts at review unless `PhaseReview` is set. `work` is the fix half of `phaseFixTurn` (prompt,
  `resetReviewScope`, worker turn); `passed` runs `ensurePhaseFixNote` and `checkpointPhaseFix`. `review` syncs and
  resets the review scope, runs `l.review`, and ticks approved reviews. `approve` reports the approval.
- **Integration.** `useLastGroupLineup` and the problem stay outside. `begin` mirrors `Group.Round` into `run.Round` and
  saves, as today. `work` renders the integration prompt and runs the worker; the failure paths call `clearTask` through
  the sink wrapper. `review` is nil under change cadence. `approve` closes the usage window and returns totals through a
  closure.
- **Final gate.** Lineup and review sync stay outside. Entry stage comes from `GateState.Stage`. `verify` is nil when
  the gate has no commands; otherwise it calls `verifyCommands` with the final config, `&gate.Checks`, and no store.
  `work` is `finalWorkerTurn` with usage summed through a closure. `review` adds `highLevelIssues` to the verdict
  issues, or returns only them when there are no final reviewers. `approve` is `approveFinalGate`.

### Rejected options

- **A helper per step** (`checkBudgets`, `recordGateFailure`, ...). The drift is in the order of steps and in which
  budget each spends; helpers leave the order in four places.
- **One loop function with flags per caller.** Keeps the four shapes inside one body and keeps the overrides under new
  names.
- **Moving the final gate's state onto the cursor.** Changes `state.json` and the resume path; out of scope.

## Verification

- **Round trace golden, recorded before any loop moves.** A new test in `round_trace_test.go`
  (`package orchestrate_test`) drives four runs through `Start` with the fake harness and records, per run: every
  event's kind, phase, task, round, attempt, verify fails, and max verify fails; every report line; the sorted file
  names in the run folder; and the final `state.json` budget, round, and stage fields. Scenarios: a task with a verify
  failure then a review issue; a phase review issue, then a fix whose verify fails, then approval; a parallel group
  whose combined verify fails once; a final gate whose verify fails, whose fix passes, whose review raises an issue, and
  which then approves. The golden is written from today's code and must not change in any later phase.
- **Loop table tests** in `round_test.go` (`package orchestrate`) with fake steps, a recording sink, and a save counter:
  stop on context, on rounds, on failure count, on three repeats; entry at each stage; saves after each failure and
  stage change; `consumed` after work; `approved` only on approval; `l.active` set during the loop and cleared after a
  stop or an error.
- **Existing budget and resume tests pass unchanged**, including `TestRunStopsAtMaxRounds`,
  `TestRunStopsOnRepeatedVerifyFailure`, `TestRunReviewIssueResetsVerifyFailures`,
  `TestRunPhaseReviewStopsAtMaxRoundsAndResumesAtFix`, `TestRunPhaseFixStopsOnRepeatedVerifyFailure`,
  `TestRunParallelGroupResumesIntegrationAfterVerifyFails`,
  `TestRunParallelGroupIntegrationStopsOnRepeatedVerifyFailure`, `TestRunFinalGateStopsWhenVerifyFailsRunOut`,
  `TestRunFinalGateResumesAtSavedFixWithFreshBudget`, the three `...ResumesWithMaxRoundsOverride` tests, and both
  `...MaxRoundsLeavesOpenReviewCheckbox` tests.
- The configured `implement.verify` checks (Go tests, lint, docs lint) pass after every phase.

## Risks

- **A shifted save or event changes a resume point or a board.** The trace golden catches any change in event numbers,
  log names, or saved fields; a diff in it fails the phase.
- **Entry checks run where the final gate did not check before.** Safe only while entry counters are fresh or reset. The
  final-gate scenarios in the golden and `TestRunFinalGateResumesAtSavedFixWithFreshBudget` cover entry at verify and at
  fix.
- **`l.active` left set after a panic or early return.** The loop clears it with `defer`; a table test checks it after a
  stop and after a step error.
- **Group lanes share the loop code.** Each lane has its own `l.active`, and the loop holds no package state, so teams
  stay independent. The parallel scenario in the golden runs with two teams.
- **The golden is flaky from timing.** It records no times or durations, and the fake harness and `Now` are fixed.

## TODO

Effort: hard (a resumable state machine that four callers share, where the saved stages, counters, events, and stop
reasons must stay identical across tasks, phase reviews, integration, and the final gate)

### Phase 1: The round loop runs tasks

- [x] Record the round trace golden from today's code for the four scenarios, then add `round.go` with `runRounds`,
      `roundSpec`, `localStage`, `fileFeedback`, and `l.active` (read first by `budgets` and `maxVerifyFails`), and move
      `lane.task` onto it. Add `round_test.go` table tests for stops, entry stages, saves, and the sink calls. The
      golden and every existing run test pass unchanged. Add "Round loop" to `GLOSSARY.md`.

### Phase 2: Phase reviews run on the loop

- [x] Move `reviewPhase` and `phaseFixTurn` onto `runRounds`: entry at review or at work from `Cursor.PhaseReview`, the
      `passed` hook for the phase fix checkpoint, and feedback removal through the sink. Add table tests for
      review-first entry and the `PhaseReview` mapping. The golden and the phase review tests pass unchanged.

### Phase 3: Integration runs on the loop

- [x] Give `runVerify` a log-name parameter and delete `l.verifyName`. Move `integrateGroup` onto `runRounds` with
      `GroupState` counters, the `begin` hook that mirrors the round into the run record, and `clearTask` on failure
      paths. Delete the integration's `l.budget` set and reset. The golden and the parallel group tests pass unchanged.

### Phase 4: The final gate runs on the loop

- [x] Add `gateStage` and `gateFeedback`, and move `finalGate` and its three step funcs onto `runRounds` with the final
      verify config, `final.verify.max_fails`, and `highLevelIssues` in the review outcome. Delete `l.budget` and
      `l.failsLimit`. Add table tests for entry at each saved gate stage and for the gate sink clearing after the fix
      turn. The golden and the final gate tests pass unchanged. Docs: in `docs/concepts/orchestrated-runs.md` "The
      loop", say that tasks, phase reviews, integration rounds, and the final gate share one round loop with the same
      budget rules.

## Reviews

- [x] Final review: agy@gemini-4-neon-high
