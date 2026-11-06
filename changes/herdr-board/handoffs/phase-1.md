# Phase 1 handoff

## Done

- `orchestrate.Cursor.Step` records the kind of turn in flight. `callHarness` saves it before every harness turn, the
  verify gate saves `verify` before running checks, and task, phase, handoff, phase-fix, and final checkpoints clear it.
  Finishing a run and starting a new phase clear it too. A stopped run keeps the step it stopped on.
- Added `orchestrate.StepVerify`, because the gate has no harness request to name its wait.
- `runview` now carries `TaskState` (`done`, `working`, `review`, `queued`), `Task.State`, `Task.Lane`, `Task.Round`,
  `Task.Blocked`, `Phase.Activity`, and `FinalGate.State`. `markWork` applies run and lane cursors to the phase or task
  they point at. A finished run marks nothing.
- Tests cover a sequential run on a task, with no step yet, in task review, in verify, and blocked; every phase-level
  step; two lanes on different tasks; every final gate stage; a finished run; and a run that never started.
- The feed is version 4. Each phase carries `tasks` and `activity`, the final gate carries `state`, and each run carries
  its `project`. `FEED_VERSION` in `feed.js` is 4. The golden JSON and the `status --json` section of
  `docs/reference/commands.md` match the new shape.
- Orchestrate tests record the saved step at each harness turn, copy `state.json` during verify, and read it at each
  task and handoff checkpoint. They also cover a blocked reviewer and a stopped-then-resumed run.

## Deviations

- `callHarness` saves a step only when the harness request names one. Synthetic test turns with an empty step would
  otherwise write a meaningless blank step and make the "no step yet maps to working" fixture harder to reason about.
- Inside a parallel group, the run cursor marks work only when its step is phase-level activity such as `integrate`.
  Live tasks come from the lane cursors, which is what the board's parallel lane cards need. The design's "run or lane
  cursor" wording did not spell out this split.
- A task's `usage` is omitted from the feed when every field is zero, the same way phase, lane, and role usage already
  are. The docs say "any `usage` it recorded".
- `FinalGate.State` maps a finished run to `done` even when no gate stage is saved. That keeps a completed change from
  showing a queued gate.

## Open issues

- The `integrate` activity is attached to the phase named by the run cursor. A board should treat it as group-level work
  rather than as that phase's own review, or it may label the wrong phase while landing a group.
- Phase 2 has no board yet, so `tsc -p internal/herdr/mod` does not exercise any new JavaScript. The only mod change this
  phase is the version bump.
- A reader can briefly see `phase-fix` in the saved step between that checkpoint clearing it and the following save.
  The window is one in-memory call, and the next save happens before the board can draw a meaningful change.

## Next-phase notes

- Read task and activity state from the feed. Do not recompute it in the mod; the binary already applies the design
  rules.
- Pin the board with `run.project`, which is the project root, not the run worktree. The change slug and `run.id` select
  the change and the exact run.
- A run that never started has every task `queued` and no activity. A finished run has tasks `done` or `queued` and no
  activity, so the stage should collapse to its compact status bar.
- Lanes and the phase checklist agree on the task each lane holds; reuse the lane number and round from the task rather
  than matching text.

## Files touched

- `docs/reference/commands.md`
- `internal/cli/cli_test.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/herdr/mod/feed.js`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/step.go`
- `internal/orchestrate/step_test.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: lint 1.2s, test 10.9s, docs 0s
- Rounds used: 1 of 2; verify failures: 0
