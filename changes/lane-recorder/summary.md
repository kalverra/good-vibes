---
slug: lane-recorder
run: 20261125-004451-lane-recorder
outcome: done
generated: 2026-11-25T01:35:12Z
---

# Run summary: lane-recorder

## Outcome

- Status: done
- Branch: lane-recorder
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 46m16s
- Cost: $1.59
- Fresh input tokens: 719804
- Cache read tokens: 30497524
- Cache write tokens: 114449
- Output tokens: 152392

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 1476174 | $1.02 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 30007995 | $0.56 |

## Phases

### Phase 1: One event builder, and the dashboard keeps its verify count

Tasks:

- [x] Add the lane recorder with `Emit`, `Progress`, and the `limits` closure. Build the run lane's recorder before `setup` and route `runner.observe`, `observePhase`, `progress`, `event`, `report`, the `EventState` sends in `save` and `saveLane`, and `complete`'s done event through the right lane's recorder; delete `runner.maxRounds`'s nil guard. Land the failing tests for the verify-count wipe (orchestrate events and the `tui` header) and the group-lane `EventState` cursor first, then the fix and the `Emit` table test. Add "Lane recorder" to `GLOSSARY.md`.

Phase totals: 1 checkpoints, 15m19s, $0.26, 14724565 input / 54330 output / 14345716 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add the lane recorder with `Emit`, `Progress`, and the `limits` closure. Build the run lane's recorder before `setup` and route `runner.observe`, `observePhase`, `progress`, `event`, `report`, the `EventState` sends in `save` and `saveLane`, and `complete`'s done event through the right lane's recorder; delete `runner.maxRounds`'s nil guard. Land the failing tests for the verify-count wipe (orchestrate events and the `tui` header) and the group-lane `EventState` cursor first, then the fix and the `Emit` table test. Add "Lane recorder" to `GLOSSARY.md`.

- Added a lane recorder with `Emit`, `Progress`, `Event`, and a `limits` closure that reads the lane's cursor and budgets
  when it sends.
- Built the run lane recorder in `Start` before `setup`, and gave each group lane its own recorder on its store.
- Routed runner `observe`, `observePhase`, `progress`, `event`, `report`, both `EventState` saves, and `complete`'s done
  event through the right lane's recorder.
- Deleted `runner.maxRounds` and its nil guard; run limits fall back to the policy before `setup`.
- Landed the verify-count and group-lane cursor tests, a recorder table test, a TUI header test, updated round-trace
  goldens, and the "Lane recorder" glossary entry.

### Phase 2: The recorder owns saving and the usage window

Tasks:

- [x] Move saving into the recorder: `Save`, `Update`, and `SaveWith` with the `r.mu` → `windowMu` order, and the window methods with `windowMu` held across the encode. Split `laneProgress` into `progressSink` and `laneBranch`, delete `saveLocked`, `runner.saveLane`, and the hand-taken `r.mu` in `setStep`, `settleChecks`, and `updateChecks`. Make `runner.save` call the run lane recorder. Add the race test for reviewers recording while the lane saves and the lock-checking observer test.

Phase totals: 1 checkpoints, 10m53s, $0.13, 6233254 input / 43715 output / 6105368 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Move saving into the recorder: `Save`, `Update`, and `SaveWith` with the `r.mu` → `windowMu` order, and the window methods with `windowMu` held across the encode. Split `laneProgress` into `progressSink` and `laneBranch`, delete `saveLocked`, `runner.saveLane`, and the hand-taken `r.mu` in `setStep`, `settleChecks`, and `updateChecks`. Make `runner.save` call the run lane recorder. Add the race test for reviewers recording while the lane saves and the lock-checking observer test.

- The lane recorder now owns `Save`, `Update`, `SaveWith`, and the usage window (`BeginWindow`, `CloseWindow`,
  `ClearWindow`, `Record`, `RecordTurn`). It holds `r.mu` then `windowMu`, refreshes the open window, copies the lane
  into the record, and encodes while both are held; `EventState` is sent after unlocking.
- Split `laneProgress` into `progressSink` (`cursor`, `setStatus`, `put`) and `laneBranch` (branch, base, head, commit,
  env profile). Deleted `saveLocked`, `runner.saveLane`, and both store `save` methods.
- Removed the hand-taken `r.mu` from `setStep`, `settleChecks`, and `updateChecks`. `updateChecks` now runs its row
  mutation and encode through `SaveWith`; `runner.save` delegates to the run lane recorder.
- Added a `-race` test that records reviewer usage while the lane saves, and a lock-checking observer test that drives
  `Save`, `SaveWith`, `updateChecks`, and a group lane save and proves no event is sent under `r.mu`.

### Phase 3: Stop through the recorder and refresh every live window

Tasks:

- [x] Replace `lane.stop`, `lane.stopContext`, `runner.stop`, and `runner.stopContext` with `recorder.Stop` and one `stopReason`. Register group recorders with the runner while their lane lives, and make the halt refresh every live window into the record and send `EventStopped` from the stopping lane. Add the stop-during-a-group test. Reword the in-flight paragraph and the "If a lane stops" line in `docs/concepts/orchestrated-runs.md` to say a stop refreshes every lane's window, adding no net lines.

Phase totals: 2 checkpoints, 18m46s, $1.17, 9924741 input / 46486 output / 9651052 cache read / 114449 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Replace `lane.stop`, `lane.stopContext`, `runner.stop`, and `runner.stopContext` with `recorder.Stop` and one `stopReason`. Register group recorders with the runner while their lane lives, and make the halt refresh every live window into the record and send `EventStopped` from the stopping lane. Add the stop-during-a-group test. Reword the in-flight paragraph and the "If a lane stops" line in `docs/concepts/orchestrated-runs.md` to say a stop refreshes every lane's window, adding no net lines.

- Moved stop onto `recorder.Stop`. It marks the lane stopped, saves it, and calls `runner.halt`; `lane.stop`,
  `lane.stopContext`, `runner.stop`, and `runner.stopContext` are gone, and one `stopReason(ctx)` names an ended context.
- `halt` keeps the first-reason-wins rule. Under `r.mu` it refreshes every live recorder's window through
  `recorder.refreshInto`, copies only that window into the lane's run-record entry, encodes once, and sends
  `EventStopped` from the stopping lane.
- Group recorders register with the runner around `runPhase` in `runLanes`, so a stop sees every lane that is running.
- Added `TestRunParallelGroupStopRefreshesEveryLaneWindow`: one lane fails mid-task with the clock advanced, and the
  record saved at the stop carries both lanes' 3000 ms windows plus an `EventStopped` naming lane 1.
- Reworded the `in_flight` paragraph and the "If a lane stops" line in `docs/concepts/orchestrated-runs.md` with no net
  line change.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/guides/herdr.md — still true: the diff only adds a TUI test that holds the dashboard's verify count. The guide makes no claim about that count that the change alters. (claude@claude-opus-5-5)
- docs/reference/commands.md — still true: `watch.go` swaps a `ctx.Err()` check for a non-blocking select with the same behavior, and no `watch` flag or output changes. (claude@claude-opus-5-5)
