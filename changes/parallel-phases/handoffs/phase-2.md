# Phase 2 handoff: Lane refactor

## Done

- Added `internal/orchestrate/lane.go` with a `lane` that holds the per-team state: the run position/record, worktree,
  change store, last verify result, and task and handoff usage behind their own mutex.
- Moved the task flow onto the lane: `task`, `approve`, `materialize`, `endPhase`, phase review and fix turns, handoff
  checkpointing, and run-log rendering.
- Moved the worker and review flow onto the lane: `workerTurn`, `runWorker`, worker permissions, turn cleanup, tick and
  branch resets, `review`, `reviewHandoff`, `runReviewers`, reviewer sessions, review-tree guard, harness calls, session
  events, transcript hints, and `feedback`.
- Moved verify onto the lane (`runVerify`) and the design/proposal/handoff readers as well.
- Added `runner.lane()`. `setup` creates one sequential lane on the run worktree, and `loop` drives tasks and phases
  through it.
- `logWriter` now records usage and sessions on its lane, falling back to the sequential lane when built without one.
- `runner` keeps the shared pieces: options, roles, adapters, prompts, run store, display, events, role selection, and
  run lifecycle.

Behavior is unchanged. Sequential runs write the same `state.json`, and every existing loop test passes without edits.

## Deviations

- `LaneState` does not exist until phase 4, so this phase's lane points at the run record itself for its state. The
  design's Approach section now says this.
- `runner` still has `run`, `worktree`, and `changes` fields. The lane points at the same values for a sequential run.
  Keeping those fields is what lets the existing white-box tests build a `runner` directly and still pass unchanged.
- The runner's lifecycle methods that read the position directly (`loop`, `startPhase`, `stop`, pending handling) were
  left on `runner`. They see the same state as the lane because both point at the run record. Phase 4 has to route
  per-lane positions through lane state instead.

## Open issues

- Phase 4 must give each lane its own `LaneState` and `gitx.Worktree`, and stop assuming every lane shares `runner.run`
  and `runner.worktree`.
- `loop` and `startPhase` still increment and reset `r.run.Task`, `r.run.Round`, and `r.run.TaskText` directly. A
  parallel lane cannot use those shared fields; phase 4 needs the lane's state to be the source of truth.
- `logWriter` has both a `runner` and an optional `lane`. Callers that create one for a parallel lane must set `lane`.
- The design's Approach snippet still shows `state *LaneState`; that struct arrives in phase 4, as noted above.

## Files touched

- `internal/orchestrate/lane.go` (new)
- `internal/orchestrate/run.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/task_totals.go`
- `changes/parallel-phases/design.md` (clarified when the lane gets `LaneState` and why `runner` keeps the sequential
  pointers)

## Next-phase notes

- Phase 3 is independent: git merge-tree support and branch-at-commit worktrees do not depend on the lane internals.
- Phase 4 adds `GroupState` and `LaneState`, replaces the lane's `*Run` with `*LaneState`, and passes the lane's own
  worktree into prompts, verify logs, transcripts, and events.
- Keep the existing loop tests untouched as the behavior guard for `teams = 1`.
- Tests run: `go test ./internal/orchestrate/`, `go test -race ./internal/orchestrate/`,
  `go vet ./internal/orchestrate/`, and `golangci-lint run ./internal/orchestrate/...` (0 issues).

## Run log

- Mode:
- Checkpoints: task-4, task-5
- Verify: passed
- Rounds used: 1 of 2
