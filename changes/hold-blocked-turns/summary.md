---
slug: hold-blocked-turns
run: 20261205-125139-hold-blocked-turns
outcome: done
generated: 2026-12-05T18:01:38Z
---

# Run summary: hold-blocked-turns

## Outcome

- Status: done
- Branch: hold-blocked-turns
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 8
- Duration: 1h34m
- Cost: $5.23
- Fresh input tokens: 1699978
- Cache read tokens: 124513565
- Cache write tokens: 408744
- Output tokens: 455958

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 4813714 | $3.49 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 122264531 | $1.74 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 1h1m | 45% |
| Worker commands | 59m8s | 43% |
| Gate checks | 11m0s | 8% |
| Review | 4m40s | 3% |
| Overlap | 41m32s | 30% |

Buckets overlap by this much because lanes ran in parallel; the Duration counts each lane once.

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -race ./internal/orchestrate/ -count=1` | test | 2 | 16m57s |
| `go test ./internal/orchestrate/ ./internal/cli/ -count=1` | test | 1 | 12m1s |
| `go test -race ./...` | test | 3 | 5m1s |
| `golangci-lint run ./internal/orchestrate/... ./internal/config/...` | lint | 2 | 2m38s |
| `go test -short ./...` | test | 7 | 2m14s |

Duplicate work:

- `go test -race ./...`: 3 runs, 5m1s; the gate ran `race` 9 times, 15m1s.
- `go test -short ./...`: 7 runs, 2m14s; the gate ran `test` 8 times, 7m20s.
- `go run ./cmd/good-vibes docs generate --check`: 15 runs, 44s; the gate ran `docs-generated` 9 times, 42s.
## Phases

### Phase 1: Hold a hosted turn blocked on a dialog

Tasks:

- [x] Hold a blocked hosted worker turn: add `Hold` to the cursor with all four kinds, `implement.wait.timeout` to config, and `harness.Holder` with `Unblocked` on the runner's `roleAdapter`. Replace `takeTurn`'s blocked branch with `holdBlocked`, which saves the markers, waits until the agent clears, the deadline passes, the run deadline passes, or the run halts, and then re-runs the turn through `ResumePending`. Make `settleBeforePrompt` return a held block. Clear a stale `Hold` on resume. Update `docs/reference/run-state.md` (the hold record) and the blocked paragraph in `docs/concepts/orchestrated-runs.md`. Add **Hold** to `GLOSSARY.md`. Amend `ARCHITECTURE.md`: the orchestration paragraph now says a blocked turn is classified and held or stopped, and the Herdr integration diagram shows a hold reaching the panel as well as a stop.
- [x] Hold blocked reviewers and parallel lanes: `takeTurns` holds each blocked reviewer in index order after the batch finishes and folds its result back before settling markers and `resetNothing`. A holding group lane leaves siblings running, and a sibling's stop ends the hold as a halt. Update the parallel-group paragraph in `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 21m30s, $0.53, 40900270 input / 110870 output / 40378626 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Hold a blocked hosted worker turn: add `Hold` to the cursor with all four kinds, `implement.wait.timeout` to config, and `harness.Holder` with `Unblocked` on the runner's `roleAdapter`. Replace `takeTurn`'s blocked branch with `holdBlocked`, which saves the markers, waits until the agent clears, the deadline passes, the run deadline passes, or the run halts, and then re-runs the turn through `ResumePending`. Make `settleBeforePrompt` return a held block. Clear a stale `Hold` on resume. Update `docs/reference/run-state.md` (the hold record) and the blocked paragraph in `docs/concepts/orchestrated-runs.md`. Add **Hold** to `GLOSSARY.md`. Amend `ARCHITECTURE.md`: the orchestration paragraph now says a blocked turn is classified and held or stopped, and the Herdr integration diagram shows a hold reaching the panel as well as a stop.

- Added `Hold` to the cursor with the `blocked`, `question`, `pre-check`, and `retry` kinds, plus `implement.wait.timeout` in config, defaults, and the generated config reference.
- Added `harness.Holder` and `roleAdapter.Unblocked`, and changed `settleBeforePrompt` to return an unprompted blocked result instead of an error.
- Replaced `takeTurn`'s blocked branch with `holdBlocked`: it saves `Pending`, `Blocker`, and `Hold`, waits for the agent, the hold deadline, the run deadline, or a run halt, then re-runs the same turn through `ResumePending` under the first deadline.
- A hold that expires stops with today's blocker and pending markers and clears `hold`; `implement.wait.timeout = "0s"` keeps the old immediate stop.
- Cleared stale holds on resume, updated `docs/reference/run-state.md`, `docs/concepts/orchestrated-runs.md`, `GLOSSARY.md`, and `ARCHITECTURE.md`, and added lane and run-level tests.
- Fixed an existing `internal/docs` error assertion to satisfy the repo lint gate.

### Task 2: Hold blocked reviewers and parallel lanes: `takeTurns` holds each blocked reviewer in index order after the batch finishes and folds its result back before settling markers and `resetNothing`. A holding group lane leaves siblings running, and a sibling's stop ends the hold as a halt. Update the parallel-group paragraph in `docs/concepts/orchestrated-runs.md`.

- `takeTurns` now lets the whole reviewer batch finish, then holds each blocked reviewer that can wait in place, in index order, and folds the settled result back into its slot before settling markers and running `resetNothing`.
- A held reviewer settles through `ResumePending`, clears `Pending`, `Blocker`, and `Hold`, and keeps its own verdict and session. A hold that times out stops the batch with today's blocked markers.
- A hold ends as a halt when a sibling lane stops the run, and a holding lane leaves sibling lanes free to keep running.
- Updated the parallel-group paragraph in `docs/concepts/orchestrated-runs.md`.
- Added tests for a held reviewer, several holds in index order, an expired batch hold, and a sibling halt beside a holding lane.

### Phase 2: Hold a hosted question and a failed pre-check

Tasks:

- [x] Hold a hosted agent's request file: add `Answered` to the runner's `Holder`, and have `takeTurn` and `takeTurns` hold a hosted request as `question` until the agent settles a new turn, reading the request path again after each answer. A headless request still stops. Update the blocker section of `docs/reference/run-state.md`.
- [x] Hold a failed `each_turn` pre-check: `checkEnvironment` saves a worker `Blocker` with the check's message and remedy and a `pre-check` hold, re-runs the checks every `implement.wait.poll` until they pass or the hold ends, and then runs the turn. Add `implement.wait.poll` to config, and update the pre-check section of `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 18m43s, $0.33, 20618022 input / 90677 output / 20270180 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Hold a hosted agent's request file: add `Answered` to the runner's `Holder`, and have `takeTurn` and `takeTurns` hold a hosted request as `question` until the agent settles a new turn, reading the request path again after each answer. A headless request still stops. Update the blocker section of `docs/reference/run-state.md`.

- Added `Answered` to `harness.Holder` and the runner's `roleAdapter`: it records the question turn's counter, waits
  for a new turn (counter moved or `working`), settles it through the normal guard, and returns its transcript and usage.
- A hosted request now holds as `question` instead of stopping. `holdTurn` dispatches dialog and question holds, and
  `holdQuestion` re-reads the request path after each answer so a second question keeps the same deadline.
- `takeTurn` and `takeTurns` both use the shared dispatch. A headless request still stops at once because a headless
  adapter is not a `Holder`.
- Extracted `newHold`, `holdContext`, and `holdExpiredFrom` so both hold kinds share the deadline, run-deadline, and
  halt exits.
- Updated the blocker and holding paragraphs of the run-state reference from `internal/orchestrate/doc.go`.

### Task 4: Hold a failed `each_turn` pre-check: `checkEnvironment` saves a worker `Blocker` with the check's message and remedy and a `pre-check` hold, re-runs the checks every `implement.wait.poll` until they pass or the hold ends, and then runs the turn. Add `implement.wait.poll` to config, and update the pre-check section of `docs/concepts/orchestrated-runs.md`.

- `checkEnvironment` now saves a `worker` blocker with the readiness report and its configured remedy, plus a
  `pre-check` hold, and re-runs the `each_turn` checks every `implement.wait.poll` until they pass or the hold ends.
- A passing check clears the blocker and hold without touching `pending`; an expired or canceled hold stops with the
  saved blocker and the readiness report as its reason.
- Added `implement.wait.poll` (default `30s`) to config, defaults, duration validation, `config show --origin`, and the
  generated configuration reference.
- `implement.RunPreChecks` now returns a `*PreCheckError` with each `PreCheckFailure`, so the lane can save every
  failure's remedy instead of parsing the printed report.
- Updated the pre-check and stopping prose in `docs/concepts/orchestrated-runs.md`, the generated run-state reference,
  and added tests for a passing hold, a repeated failure that keeps the first deadline, and a deadline stop.

### Phase 3: Retry transient harness failures

Tasks:

- [x] Retry a failed turn that matches `implement.retry.patterns`, has no `Pending`, and did not time out, in both `takeTurn` and `takeTurns`. Save a `retry` hold between tries, back off with doubling, reuse the failed result's session, and append `--- retry n/m ---` to the transcript. Retries spend no verify, round, or no-change budget. Add `implement.retry` to config, and add retries to "Stopping and observing" in `docs/concepts/orchestrated-runs.md` and to `docs/reference/config.md`.

Phase totals: 1 checkpoints, 13m14s, $0.27, 21548577 input / 62510 output / 21310234 cache read / 0 cache write tokens

Checkpoints: task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Retry a failed turn that matches `implement.retry.patterns`, has no `Pending`, and did not time out, in both `takeTurn` and `takeTurns`. Save a `retry` hold between tries, back off with doubling, reuse the failed result's session, and append `--- retry n/m ---` to the transcript. Retries spend no verify, round, or no-change budget. Add `implement.retry` to config, and add retries to "Stopping and observing" in `docs/concepts/orchestrated-runs.md` and to `docs/reference/config.md`.

- `takeTurn` retries a failed try when its error text or the last 40 lines of its transcript match
  `implement.retry.patterns`, the role has no pending prompt, the failure is not a call timeout, and tries remain.
- Between tries the lane saves a `retry` hold with `try`, `of`, and the next try time, sleeps the doubled backoff, then
  reuses the failed result's session and appends `--- retry n/m ---` to the same transcript.
- `takeTurns` retries failed reviewers in index order after the batch finishes, before the hold pass, so a reviewer retry
  never delays a sibling and a retry that blocks still reaches the hold path.
- Added `[implement.retry]` (`max_tries`, `backoff`, `patterns`) to config, defaults, duration and pattern validation,
  `config show --origin`, and the generated configuration reference.
- Added retries to "Stopping and observing" in `docs/concepts/orchestrated-runs.md` and tests for matching by error and
  by transcript tail, session reuse, retry markers, the saved hold, non-matching failures, pending prompts, call
  timeouts, spent tries, and reviewer batches.

### Phase 4: Show holds in every view

Tasks:

- [x] Resolve the hold in `runview` beside the blocker, carry it into `status`, `watch`, `report`, the dashboard, and the feed's `hold` field, and word each kind as the design's table does. Update `docs/reference/run-state.md` and the feed testdata.
- [x] Show the panel banner during a hold with **Open** and the deadline and no **Resume**, and raise one `notify` per hold. Update `docs/guides/herdr.md`.

Phase totals: 3 checkpoints, 40m14s, $4.06, 42621354 input / 183850 output / 41669419 cache read / 408744 cache write tokens

Checkpoints: task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Resolve the hold in `runview` beside the blocker, carry it into `status`, `watch`, `report`, the dashboard, and the feed's `hold` field, and word each kind as the design's table does. Update `docs/reference/run-state.md` and the feed testdata.

- `runview` now resolves a live lane hold beside the blocker: `View.Hold`, `View.Holding`, and `Blocker.Hold` carry the saved kind, bounds, and retry budget.
- Heading and recovery wording live in `internal/runview/hold.go` and cover `blocked`/`question`, `pre-check`, and `retry`. A hold past `Until` is no longer live and falls back to stopped wording.
- `status`, `watch`, the dashboard, and the end-of-run report render the hold heading, suppress Resume while the lane waits, and offer Resume once the hold expires. The feed carries `hold` on run and lane blockers. `docs/reference/run-state.md` documents the wording, resolution, and feed field.
- Added runview, feed, watch, CLI, dashboard, and report tests, plus a live hold in the feed fixture and its golden.

### Task 7: Show the panel banner during a hold with **Open** and the deadline and no **Resume**, and raise one `notify` per hold. Update `docs/guides/herdr.md`.

- The panel banner words a live hold like `runview`: `Worker needs you · waiting 2m, gives up at 16:40`, a pre-check hold names the failing check, and a retry hold gets the transient-failure wording if a feed ever carries one.
- A live hold keeps **Open**, hides **Resume**, and leaves the run's saved question and remedy in the banner. Once the hold passes its `until`, the same banner falls back to stopped wording and offers **Resume**, because the process that waited is gone.
- The panel raises one `notify` per hold, keyed by run, lane, role, and `since`, so repeated feed polls and redraws do not notify twice.
- `docs/guides/herdr.md` now describes the hold banner, its notification, the no-Resume wait, and the timeout that turns a hold back into a stop.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: the diff adds `implement.wait` and `implement.retry` keys and their validation, but the layer order, env naming, and profile merge rules this doc owns are unchanged; the new keys are documented in docs/reference/config.md, which the change updated. (docs:claude@claude-opus-5-5)
- docs/concepts/implement-sessions.md — still true: precheck.go only exports the failure type (`PreCheckError`) and prints the same report, so a session's pre-check behavior is unchanged; harness.go adds the `Holder` interface and rewords `Blocked`, which only affect orchestrated runs and are covered in the updated docs/concepts/orchestrated-runs.md. Nothing in the adapter, folder-access, or discovery sections changed. (docs:claude@claude-opus-5-5)
- docs/concepts/living-docs.md — still true: docs_test.go swaps one `assert` for `require` with no behavior change. (docs:claude@claude-opus-5-5)
