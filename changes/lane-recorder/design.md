# Design: One recorder for lane position, events, and saves

## Context

All the code lives in `internal/orchestrate`. A run has one `runner` and one or more `lane`s. The run lane (`r.seq`) is
built in `setup`. Group lanes come from `prepareLanes` and run in parallel goroutines in `runLanes`. A lane's `store`
(`laneProgress`) is `runProgress` (the run record) or `groupProgress` (a live `*LaneState` that is cloned into
`Run.Group.Lanes[i]` on save).

Today's recording code, by owner:

| Concern | Runner (`run.go`) | Lane (`lane.go`) |
| --- | --- | --- |
| Event builder | `observe`: run cursor, no Attempt, VerifyFails, MaxVerifyFails, Lane | `observe`: lane cursor plus all four |
| Phase event | `observePhase` | `observePhase`, `observeTask` |
| Display | `progress`, `event` | `progress`, `event` |
| Save | `save` (run lock, snapshots `r.seq` only, sends `EventState`), `saveLane` | `save` (snapshot, then store), `saveStep` |
| Locked writes | none | `setStep`, `settleChecks`, `updateChecks` take `r.mu` by hand and call `store.saveLocked` |
| Stop | `stop` (run lock, snapshots `r.seq` only), `stopContext` | `stop` (lane status, save, `r.stop`), `stopContext`, `stopBlocked` |
| Usage window | none | `beginTask`, `closeWindow`, `clearTask`, `snapshotInFlight`, `addRoleUsage`, `addRoleDuration` under `taskMu` |

```mermaid
flowchart TD
  subgraph runner
    RO[observe: thin event]
    RS[save: r.mu, snapshot r.seq, EventState]
    RSL[saveLane: r.mu, clone lane, EventState with run cursor]
    RST[stop: r.mu, snapshot r.seq only]
  end
  subgraph lane
    LO[observe: full event]
    LS[save]
    LCK[setStep, updateChecks: r.mu by hand]
    W[usage window: taskMu]
  end
  subgraph laneProgress
    RP[runProgress.save] --> RS
    GP[groupProgress.save] --> RSL
    SL[saveLocked: caller holds r.mu]
  end
  LS --> W
  LS --> RP
  LS --> GP
  LCK --> SL
  RO --> OBS[Observer + display, eventMu]
  LO --> OBS
```

### The bugs this design proves first

1. **Verify count wipe.** `tui.applyPosition` sets `m.verifyFails = event.VerifyFails` on every event. A run lane save
   goes `lane.save` → `runProgress.save` → `runner.save` → `runner.observe(EventState)`, which sends zero. So after a
   failed verify, the next save clears `verify 1/3` on the dashboard while the cursor still holds `VerifyFails = 1`.
   `runner.report` (`EventLog`) and `runner.progress` do the same.
2. **Group cursor mixup.** `groupProgress.save` → `runner.saveLane` → `runner.observe(EventState)` sends the run
   cursor's phase, task, and round with `Lane = 0`, not the saving lane's. The dashboard then jumps to the group's first
   phase.

### Constraints

- `lane-ownership`: one lane type. Only where progress is saved differs.
- `usage-rollup`: `Usage` and `Run.Usage(scope)` stay as they are. The window rules stay: wall-clock duration, updated
  on save and close, cleared at checkpoint.
- `live-run-view`: check rows are written under the run lock across row update, lane copy, and encode, so parallel
  checks cannot lose a row.
- `run-branch-materialize`: the run loop calls the `Materialize` core, which sets `BranchHead` and `CommitPer` and never
  saves. The caller saves under its own lock. `runProgress.commit` keeps calling `runner.materialize`.
- `run-policy`: `runner.policy` is a snapshot built at run start. `lane.maxVerifyFails` reads `Policy.MaxVerifyFails`
  unless the active round loop sets its own.
- The event wire shape, `state.json` layout, and feed version stay the same.

## Approach

### The recorder

Each lane gets one **lane recorder**. It owns the lane's cursor access, usage window, events, and saving. The runner
keeps the shared services the recorder uses: the run record, `Store`, observer, display, and the two shared locks.

```go
// recorder owns one lane's progress record, usage window, events, and saves.
type recorder struct {
	r      *runner
	sink   progressSink
	lane   int          // scope.number: 0 for the run lane
	limits func() limits // round and verify budgets of the loop the lane is in

	windowMu      sync.Mutex // guards Cursor.InFlight and windowStarted
	windowStarted time.Time
}

// limits are the budget fields every event carries.
type limits struct {
	MaxRounds, Attempt, VerifyFails, MaxVerifyFails int
}

// progressSink is where a recorder keeps its cursor. Only it differs by lane kind.
type progressSink interface {
	cursor() *Cursor
	setStatus(string)  // the run record ignores it
	put(run *Run) error // copy into the run record; caller is the recorder, under r.mu
}

func (c *recorder) Emit(kind EventKind, mutate func(*Event)) // the one event builder
func (c *recorder) Progress()                                // display + EventProgress
func (c *recorder) Save() error                              // snapshot, put, encode, EventState
func (c *recorder) Update(mutate func(*Cursor))              // locked cursor write, no save
func (c *recorder) SaveWith(mutate func(*Cursor)) error      // locked write + save in one hold
func (c *recorder) BeginWindow()
func (c *recorder) CloseWindow() Usage
func (c *recorder) ClearWindow()
func (c *recorder) Record(role, model string, u harness.Usage)
func (c *recorder) RecordTurn(role string, d time.Duration)
func (c *recorder) Stop(reason string) error
```

`limits` is a closure the lane sets when it is built: lineup `MaxRounds`, the active loop's `Budgets` or the cursor's,
and `lane.maxVerifyFails()` (which reads `runner.policy`). Before setup builds the run lane, the run lane recorder's
`limits` returns the policy's values and the zero budgets, so events on a failed start still build. That replaces the
nil check in `runner.maxRounds`.

The rest of `laneProgress` (branch, base, head, commit, env profile) is not recording. It stays on the lane as
`laneBranch`, implemented by the same two structs. `save` and `saveLocked` leave it; `cursor`, `setStatus`, and `put`
move to `progressSink`. A lane keeps one `store` of a combined `laneStore` interface that embeds both, so a test lane
still sets one field. `SaveWith` is the quiet save: it sends no `EventState`, so a check update does not reload a
display once per check.

```mermaid
classDiagram
  class recorder {
    sink progressSink
    lane int
    limits func
    windowMu
    Emit() Progress() Save() Update() SaveWith()
    BeginWindow() CloseWindow() ClearWindow() Record() RecordTurn()
    Stop()
  }
  class progressSink {
    <<interface>>
    cursor() setStatus() put()
  }
  class laneBranch {
    <<interface>>
    branch() base() head() commit() envProfile() setEnvProfile()
  }
  class runProgress
  class groupProgress
  class lane {
    rec *recorder
    tree laneBranch
  }
  class runner {
    rec *recorder (run lane)
    live map of group recorders
    mu, eventMu
  }
  progressSink <|.. runProgress
  progressSink <|.. groupProgress
  laneBranch <|.. runProgress
  laneBranch <|.. groupProgress
  recorder --> progressSink
  lane --> recorder
  runner --> recorder
```

### Who calls what

The runner builds its run lane recorder in `Start`, before `setup`, with a `runProgress` sink. `newRunLane` takes that
recorder; `newGroupLane` builds its own with a `groupProgress` sink and keeps it on that lane's store until the lane is
landed or the group ends. Every runner method that built events or saved now calls the run lane recorder:
`runner.observe`, `observePhase`, `progress`, `event`, `save`, `report`'s log event, `complete`'s done event. `saveLane`
is deleted. Lane methods `observe`, `progress`, `save`, `setStep`, `updateChecks`, `settleChecks`, and the window
methods become thin calls into `l.rec` or go away. Event kinds with their own fields (`observeTask`, `recordUsage`) keep
their mutate closures.

### One lock rule

```mermaid
flowchart LR
  MU[r.mu: run record and every recorder cursor write] --> WIN[recorder.windowMu: InFlight]
  EV[r.eventMu: observer and display] -.never held with.-> MU
```

- `Save`, `SaveWith`, and `Update` take `r.mu`. `Save` and `SaveWith` then take `windowMu`, refresh the window's
  duration, `put` the cursor into the run record, encode, and release both. Holding `windowMu` across the encode makes
  "do not save while reviewers record usage" a lock instead of a comment.
- `Record` and `RecordTurn` take only `windowMu`. They never take `r.mu`, so the order `r.mu` → `windowMu` cannot
  deadlock.
- `Emit` and `Progress` take only `r.eventMu`, and always after `r.mu` is released. `Save` sends `EventState` after
  unlocking, as today.
- No code outside `recorder.go` names `r.mu` for cursor or record writes. Wall, grid, and landing reads of
  `Run.Group.Lanes` keep their own short `r.mu` holds; they read, they do not record.

```mermaid
sequenceDiagram
  participant L as lane step
  participant C as recorder
  participant MU as r.mu
  participant W as windowMu
  participant S as Store
  participant O as observer
  L->>C: Save()
  C->>MU: lock
  C->>W: lock
  C->>C: refresh InFlight duration
  C->>C: sink.put(run)
  C->>S: Save(run)
  C->>W: unlock
  C->>MU: unlock
  C->>O: Emit(EventState) with this lane's cursor and limits
```

### Stop

`recorder.Stop(reason)` sets the sink's status to stopped, saves its lane, and calls `runner.halt(reason, from)` with
itself as `from`. `halt` keeps today's first-reason-wins rule. Under `r.mu` it takes each live recorder's `windowMu` in
turn through `recorder.refreshInto`, refreshes its window, and copies only that window into the lane's run-record entry
(`Run.Group.Lanes[i].Cursor.InFlight` or the run cursor). It copies nothing else, because another lane's goroutine
writes the rest of its cursor without the lock. Then it encodes once, writes the stopped summary, and emits
`EventStopped` from `from`, so the event names the stopping lane. `lane.stop`, `lane.stopContext`, `runner.stop`, and
`runner.stopContext` become `recorder.Stop` and one shared `stopReason(ctx)`.

```mermaid
stateDiagram-v2
  [*] --> running
  running --> halting: first recorder.Stop
  halting --> stopped: refresh every live window, encode once, EventStopped from that lane
  running --> stopped_late: later Stop from another lane
  stopped_late --> stopped: keep first reason, save own lane
```

### Rejected options

- **Make every event fill lane fields at the observer.** The observer would need the lanes, and the run record has no
  live budgets.
- **Keep `runner.observe` and add the missing fields there.** It would still read the run cursor for a group lane's
  save, which is bug 2.
- **Copy a whole live group cursor on stop.** Another lane's goroutine writes its cursor without the run lock, so the
  copy would race. Only the window is guarded.
- **Fix the dashboard to ignore zero verify counts.** A passing gate must clear the count, so zero is a real value.

## Verification

- **Bug 1.** An orchestrate test with a recording observer: a task whose first verify fails, then passes. Every event
  from the save that follows the failing `EventVerifyDone` through the next worker turn, including `EventState`, carries
  `VerifyFails = 1` and the policy's `MaxVerifyFails`. Fails on today's code at the `EventState`. A `tui` test folds
  that event sequence into the dashboard and asserts `verify 1/N` stays in the header.
- **Bug 2.** A two-lane parallel group test: every `EventState` caused by a group lane save carries that lane's `Lane`,
  `Phase`, and `Task`. Fails today with `Lane = 0` and the run cursor's phase.
- **Event shape.** Table test over `recorder.Emit` for the run lane before setup, the run lane after setup, a group
  lane, and a lane inside an integration or final-gate loop (budgets from `active`). Every event kind the runner sent
  before now carries the same position fields.
- **Stop during a group.** Two lanes, one stops mid-task with the clock advanced. The saved record shows both lanes'
  `in_flight.duration_ms` at the stop time, and `EventStopped` names the stopping lane.
- **Races.** Parallel reviewers calling `Record` while the lane saves, and two lanes saving and updating checks at once,
  under `go test -race`. A deadlock test with a lock-checking observer (like `lockObserver`) asserts no event is sent
  while `r.mu` is held.
- Existing resume, round-trace, group, check-row, and runview tests pass unchanged. `go test -race ./...`,
  `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Risks

- **Deadlock.** A path that emits while holding `r.mu`, or takes `r.mu` while holding `windowMu`. The lock-checking
  observer test and `-race` runs catch most; review checks that only `recorder.go` takes `r.mu` for records.
- **Lost progress on stop.** A wrong save order in `Stop` could drop the stopping lane's last cursor write. The stop and
  resume tests cover the run lane and a group lane.
- **Changed event values break a view.** Events now carry real budgets where they carried zero. A view that treated zero
  as "unknown" could change. The round-trace golden and dashboard tests show any drift.
- **Slower reviewer usage.** `Record` now waits for an encode in flight. Encodes are small and rare next to turns.
- **Overlap with `shared-check-slots`.** If it lands first, its slot-wait rows go through `updateChecks`, which this
  change moves onto `SaveWith`. Whichever lands second rebases onto the other's call site.

## TODO

### Phase 1: One event builder, and the dashboard keeps its verify count

Complexity: medium (moves every runner event onto the run lane's builder; the worker must keep each event kind's own
fields and handle the run lane before setup) Risk: medium (changes values on every event the dashboard and feed see; the
new failing tests, round-trace golden, and dashboard tests cover it)

- [x] Add the lane recorder with `Emit`, `Progress`, and the `limits` closure. Build the run lane's recorder before
      `setup` and route `runner.observe`, `observePhase`, `progress`, `event`, `report`, the `EventState` sends in
      `save` and `saveLane`, and `complete`'s done event through the right lane's recorder; delete `runner.maxRounds`'s
      nil guard. Land the failing tests for the verify-count wipe (orchestrate events and the `tui` header) and the
      group-lane `EventState` cursor first, then the fix and the `Emit` table test. Add "Lane recorder" to
      `GLOSSARY.md`.

### Phase 2: The recorder owns saving and the usage window

Complexity: high (moves three locks into one module across parallel reviewers, parallel lanes, and live check rows,
where a wrong order deadlocks or races) Risk: medium (no layout change, but a wrong save loses progress on a stop;
resume, check-row, and group tests plus `-race` cover it)

- [x] Move saving into the recorder: `Save`, `Update`, and `SaveWith` with the `r.mu` → `windowMu` order, and the window
      methods with `windowMu` held across the encode. Split `laneProgress` into `progressSink` and `laneBranch`, delete
      `saveLocked`, `runner.saveLane`, and the hand-taken `r.mu` in `setStep`, `settleChecks`, and `updateChecks`. Make
      `runner.save` call the run lane recorder. Add the race test for reviewers recording while the lane saves and the
      lock-checking observer test.

### Phase 3: Stop through the recorder and refresh every live window

Complexity: high (concurrent stops across lanes, first-reason-wins, and copying only the guarded window from goroutines
that own the rest of their cursor) Risk: medium (a stop that saves wrongly breaks resume; stop-and-resume and group-stop
tests cover it)

- [x] Replace `lane.stop`, `lane.stopContext`, `runner.stop`, and `runner.stopContext` with `recorder.Stop` and one
      `stopReason`. Register group recorders with the runner while their lane lives, and make the halt refresh every
      live window into the record and send `EventStopped` from the stopping lane. Add the stop-during-a-group test.
      Reword the in-flight paragraph and the "If a lane stops" line in `docs/concepts/orchestrated-runs.md` to say a
      stop refreshes every lane's window, adding no net lines.

## Reviews

- [x] Final review: claude@claude-opus-5-5
