---
slug: role-turn
run: 20261130-192142-role-turn
outcome: done
generated: 2026-11-30T20:08:41Z
---

# Run summary: role-turn

## Outcome

- Status: done
- Branch: role-turn
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 43m43s
- Cost: $1.39
- Fresh input tokens: 599623
- Cache read tokens: 27229448
- Cache write tokens: 87551
- Output tokens: 174334

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 1390037 | $0.86 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 26700919 | $0.53 |

## Phases

### Phase 1: One Turn module for single turns

Tasks:

- [x] Add `turn.go` with `mayTouch`, `turnSpec`, `turnResult`, `turnFailure`, and `takeTurn`, owning the request, session, `ResumePending`, step save, events, blocker outcome, and the Turn guard for the work and path policies. Move `resumePending`, `clearBlocked`, `clearBlocker`, `stopBlocked`, `revertAgentTicks`, and `restoreBranch` in as private helpers. Make `workerAttempt` call `takeTurn` with `mayTouchWork`, drop its `designBefore` argument and `runWorker` and `afterTurn`, and update its five callers. Add `turn_internal_test.go` covering blocked, resumed, cleared; blocked before the prompt; failure keeping pending; and the worker policy on an ok and a blocked turn. Docs: in `docs/concepts/orchestrated-runs.md`, say under "What the binary owns" that the binary undoes ticks and branch moves after every worker turn, blocked or not. Add **Turn guard** and **May-touch policy** to `GLOSSARY.md` after **Turn**.
- [x] Make the close-out turn one `takeTurn` call with `mayTouchPath(closeout.md)`: remove `runCloseout`, `closeoutTurn`, and `guardCloseoutTree`, keep the stop-on-cancel rule in `closeoutAttempt`, and reset to the first turn's `before` tree when the close-out fails. Test a stray file kept out and a failed close-out leaving the tree clean, and keep `closeout_test.go` passing. Docs: the close-out paragraph in `docs/concepts/orchestrated-runs.md` names the path policy and that it also holds on a blocked turn.

Phase totals: 2 checkpoints, 18m48s, $0.22, 10561187 input / 73862 output / 10321854 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `turn.go` with `mayTouch`, `turnSpec`, `turnResult`, `turnFailure`, and `takeTurn`, owning the request, session, `ResumePending`, step save, events, blocker outcome, and the Turn guard for the work and path policies. Move `resumePending`, `clearBlocked`, `clearBlocker`, `stopBlocked`, `revertAgentTicks`, and `restoreBranch` in as private helpers. Make `workerAttempt` call `takeTurn` with `mayTouchWork`, drop its `designBefore` argument and `runWorker` and `afterTurn`, and update its five callers. Add `turn_internal_test.go` covering blocked, resumed, cleared; blocked before the prompt; failure keeping pending; and the worker policy on an ok and a blocked turn. Docs: in `docs/concepts/orchestrated-runs.md`, say under "What the binary owns" that the binary undoes ticks and branch moves after every worker turn, blocked or not. Add **Turn guard** and **May-touch policy** to `GLOSSARY.md` after **Turn**.

- Added `internal/orchestrate/turn.go` with `mayTouch`, `turnSpec`, `turnResult`, `turnFailure`, `takeTurn`, and the
  Turn guard for the `touchWork` and `touchPath` policies.
- Moved `resumePending`, `clearBlocked`, `clearBlocker`, `stopBlocked`, `revertAgentTicks`, and `restoreBranch` into
  `turn.go` as private lane helpers.
- `workerAttempt` now builds a `turnSpec` with `mayTouchWork()`, runs `takeTurn`, and stops only when `takeTurn` returns
  a `*turnFailure`. Its `designBefore` argument and `runWorker` are gone, and all five callers pass the shorter signature.
- Added `turn_internal_test.go` for blocked, resumed, and cleared; blocked before the prompt; failure keeping pending;
  worker ticks and commits on an ok and a blocked turn; and the path policy keeping its file on success and nothing on
  failure.
- Documented the always-on worker guard under "What the binary owns" and added **Turn guard** and **May-touch policy** to
  `GLOSSARY.md`.

### Task 2: Make the close-out turn one `takeTurn` call with `mayTouchPath(closeout.md)`: remove `runCloseout`, `closeoutTurn`, and `guardCloseoutTree`, keep the stop-on-cancel rule in `closeoutAttempt`, and reset to the first turn's `before` tree when the close-out fails. Test a stray file kept out and a failed close-out leaving the tree clean, and keep `closeout_test.go` passing. Docs: the close-out paragraph in `docs/concepts/orchestrated-runs.md` names the path policy and that it also holds on a blocked turn.

- The close-out now runs one `takeTurn` call with `mayTouchPath(closeout.md)`, so the path policy guards its file and
  resets every other edit on success, block, and failure.
- Removed `runCloseout`, `closeoutTurn`, and `guardCloseoutTree`, along with the now-dead `afterTurn` and
  `restoreBranch` helpers.
- `closeoutAttempt` keeps the stop-on-cancel rule: a canceled turn saves its spend and stops, while any other failed
  turn is a soft close-out failure.
- A failed close-out, including a failed repair after a partial first file, resets to the first turn's `before` tree.
- Added coverage for a blocked path-policy turn keeping its file and dropping a stray one, and for a failed close-out
  repair leaving the tree clean. Updated the existing stray-file test for the Turn guard's warning text.
- The close-out paragraph in `docs/concepts/orchestrated-runs.md` names the `mayTouchPath(closeout.md)` policy and says
  the guard also runs on a blocked turn.

### Phase 2: Reviewer batches and the last marker writes

Tasks:

- [x] Add `takeTurns` with one snapshot and one `mayTouchNothing` guard per batch, the step saved once before the goroutines, and markers and sessions settled in index order. Make `runReviewers` build specs, call `takeTurns`, and only archive and parse verdicts and send done events. Remove `checkReviewTree` and the hand-taken `preTree` in `review`, `reviewHandoff`, `finalReview`, and `reaskDocVerdicts`, and fold `turn` and `reviewerTurn` in `session.go` onto `turnSpec`. Test a reviewer edit reset and stopped, an edit plus a block, a batch with one blocked reviewer, and the save-once order under `-race`. Docs: the reviewer paragraph under "What the binary owns" and the final-gate reviewer sentence in `docs/concepts/orchestrated-runs.md` say the reset runs after every reviewer batch, blocked or not.
- [x] Route the last marker writes through `turn.go`: `endPhase`'s legacy worker branch calls `abandonTurn`, and `runner.beginPhase` calls the marker reset. Test the legacy handoff resume and the close-out exception, and check the "Pending and blocker" section of `docs/reference/run-state.md` still matches the rules, rewriting any sentence that no longer does.

Phase totals: 3 checkpoints, 24m11s, $1.15, 17054843 input / 96167 output / 16642738 cache read / 87551 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `takeTurns` with one snapshot and one `mayTouchNothing` guard per batch, the step saved once before the goroutines, and markers and sessions settled in index order. Make `runReviewers` build specs, call `takeTurns`, and only archive and parse verdicts and send done events. Remove `checkReviewTree` and the hand-taken `preTree` in `review`, `reviewHandoff`, `finalReview`, and `reaskDocVerdicts`, and fold `turn` and `reviewerTurn` in `session.go` onto `turnSpec`. Test a reviewer edit reset and stopped, an edit plus a block, a batch with one blocked reviewer, and the save-once order under `-race`. Docs: the reviewer paragraph under "What the binary owns" and the final-gate reviewer sentence in `docs/concepts/orchestrated-runs.md` say the reset runs after every reviewer batch, blocked or not.

- Added `takeTurns` with one worktree snapshot, one `mayTouchNothing` guard per batch, the shared step saved once
  before the goroutines, and markers and sessions settled in index order.
- `runReviewers` now builds `turnSpec`s, calls `takeTurns`, and only archives verdict and prompt files, parses
  verdicts, and sends done events.
- Removed `checkReviewTree` and the hand-taken `preTree` from `review`, `reviewHandoff`, and `finalReview`. Folded the
  private `turn` struct and `reviewerTurn` onto `turnSpec`.
- Added tests for a reviewer edit that is reset and stops, an edit plus a block, a three-reviewer batch with one
  blocked reviewer, and the save-once order. The batch tests pass under `go test -race`.
- Updated the reviewer paragraph under "What the binary owns" and the final-gate reviewer sentence in
  `docs/concepts/orchestrated-runs.md`.

### Task 4: Route the last marker writes through `turn.go`: `endPhase`'s legacy worker branch calls `abandonTurn`, and `runner.beginPhase` calls the marker reset. Test the legacy handoff resume and the close-out exception, and check the "Pending and blocker" section of `docs/reference/run-state.md` still matches the rules, rewriting any sentence that no longer does.

- `endPhase`'s legacy handoff branch now calls `l.abandonTurn("worker")`, which drops a stale worker pending marker,
  its blocker, and its open window unless the step is `close-out`.
- `runner.beginPhase` calls `l.resetMarkers()` on the run lane instead of writing `Pending` and `Blocker` itself.
- Added tests for the legacy handoff marker reset, the close-out exception that keeps both markers, and the phase
  boundary reset.
- Extended the "Pending and blocker" section of `docs/reference/run-state.md` with the phase-boundary reset and the
  close-out exception.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
