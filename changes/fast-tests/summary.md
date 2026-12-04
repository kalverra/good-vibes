---
slug: fast-tests
run: 20261204-013025-fast-tests
outcome: done
generated: 2026-12-04T02:20:22Z
---

# Run summary: fast-tests

## Outcome

- Status: done
- Branch: fast-tests
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 11 of 11
- Phases: 5
- Checkpoints: 11
- Duration: 46m39s
- Cost: $0.67
- Fresh input tokens: 888250
- Cache read tokens: 24866146
- Cache write tokens: 0
- Output tokens: 211160

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 25965556 | $0.67 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 19m15s | 41% |
| Worker commands | 14m13s | 30% |
| Worker other | 2m19s | 5% |
| Gate checks | 10m49s | 23% |
| Other | 2s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -count=1 ./internal/orchestrate/` | test | 3 | 2m2s |
| `good-vibes verify test-runs` | other | 1 | 1m37s |
| `go test ./internal/orchestrate/ ./internal/cli/` | test | 1 | 58s |
| `/usr/bin/time -p go test -count=1 ./... >/tmp/full-after.out 2>/tmp/full-after.time` | other | 1 | 49s |
| `go test -short ./internal/orchestrate/ ./internal/cli/ ./internal/ship/ ./internal/publish/ ./internal/closing/ ./internal/harness/ -count=1` | test | 1 | 47s |

Duplicate work:

- `go test -short ./...`: 1 run, 15s; the gate ran `test` 11 times, 9m55s.
## Phases

### Phase 1: Make tests hermetic and sleep-free

Tasks:

- [x] Default the cli test harness's model discovery to a fake catalog so no cli test starts `agy` or `opencode`, and keep tests that set their own `discover` working
- [x] Add `Now` to `implement.PreCheckOptions`, pass orchestrate's `Options.Now` through both pre-check call sites, and replace the two slow-check sleeps with a fake clock

Phase totals: 2 checkpoints, 6m4s, $0.06, 1848098 input / 16383 output / 1758884 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Default the cli test harness's model discovery to a fake catalog so no cli test starts `agy` or `opencode`, and keep tests that set their own `discover` working

- `newHarness` now defaults `discover` to a fixed catalog with `claude` and `opencode`, so no cli test probes an installed harness binary.
- Tests that set their own `discover` still override the default.
- `go test -count=1 ./internal/cli/` passes, and with failing `agy`/`opencode` stubs first on `PATH` the stubs record no calls.

### Task 2: Add `Now` to `implement.PreCheckOptions`, pass orchestrate's `Options.Now` through both pre-check call sites, and replace the two slow-check sleeps with a fake clock

- `implement.PreCheckOptions` gains `Now func() time.Time`; nil still means `time.Now`, and `RunPreChecks` uses it to time both configured and built-in checks.
- `orchestrate.Start` passes `Options.Now` at start/resume, and `lane.checkEnvironment` passes it for each-turn checks; `cli` passes nil.
- The two slow-check tests advance a fake clock inside `Exec` instead of sleeping, so `TestRunPreChecksWarnsAboutSlowCheck` finishes in about 0 ms and `TestEachTurnPreCheckReportsSlowCheck` no longer waits 2 s.

### Phase 2: Skip git calls whose answer nobody reads

Tasks:

- [x] Write the pre-turn tree only for path turns and reviewer batches, document `turnResult.before` accordingly, and update the worker policy test
- [x] Take the gate's before and after status snapshots only when a reading check runs, and hash the change copy's files in one `hash-object` call
- [x] Add the run-level git budget test with a counting `git` shim on `PATH`, pinned to the measured count

Phase totals: 3 checkpoints, 11m12s, $0.14, 4636659 input / 33201 output / 4375578 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Write the pre-turn tree only for path turns and reviewer batches, document `turnResult.before` accordingly, and update the worker policy test

- `snapshotTurn` writes the worktree tree only for `touchPath` and `touchNothing`; a `touchWork` guard now reads just the head and the design text.
- `turnResult.before` and `turnGuard.before` are documented as set for path turns and reviewer batches only.
- `TestTakeTurnWorkerPolicy` asserts the worker turn reports no `before`, and `TestTakeTurnPathPolicy` pins that a path turn still reports one. Tick and commit reversion coverage is unchanged.

### Task 4: Take the gate's before and after status snapshots only when a reading check runs, and hash the change copy's files in one `hash-object` call

- `gate.Run` decides which reading checks run before it snapshots, and takes the before and after `Snapshot` only when at least one reader will run. With no reader, `Moved` stays nil and the gate starts no `git status` processes.
- Skipped readers are still reported after the base snapshot, so a progress callback cannot write between the fixing checks and the measured tree.
- `recordChangeCopy` collects the change folder's files and hashes them in one `git hash-object -- <paths...>` call through a new `gitx.HashObjects`, mapping the output lines back to the paths by position.
- `TestRunSkipsReaderSnapshotsWhenNoReaderRuns` counts `git status` processes with a PATH shim, `TestHashObjectsHashesEveryPathInOneCall` pins one call for many paths and zero for an empty list, and `TestRecordChangeCopyHashesEveryFile` covers one file, two files, and a file with a space in its name.

### Task 5: Add the run-level git budget test with a counting `git` shim on `PATH`, pinned to the measured count

- `TestRunGitBudget` drives one fixed single-phase, two-task run (`runTwoTaskPhaseDesign`, one reading `true` check, closeout off) and pins it at 75 git processes.
- A `countGitCalls` helper puts a POSIX `git` shim first on `PATH` with `t.Setenv`, appends one byte per process, and forwards to the real git. The test is non-parallel and skips on Windows.
- The shim counts every git process the run starts, not just calls through `gitx`, so a call added anywhere in the run loop moves the count.
- Checked the guard bites: a temporary extra `Head` lookup in the task loop raised the count to 78 and failed the test; the edit was reverted.

### Phase 3: Read refs without starting git

Tasks:

- [x] Add the `gitx` ref reader with git fallback, route `RefHash`, `Head`, `Worktree.Head`, `refExists`, and `CurrentBranch` through it, and prove it with the differential test across repository states
- [x] Lower the `gitx` and run-level budgets to the new counts, and note the narrowed shell-out rule in the `gitx` package doc

Phase totals: 2 checkpoints, 8m14s, $0.11, 3514805 input / 43554 output / 3401918 cache read / 0 cache write tokens

Checkpoints: task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add the `gitx` ref reader with git fallback, route `RefHash`, `Head`, `Worktree.Head`, `refExists`, and `CurrentBranch` through it, and prove it with the differential test across repository states

- Added `internal/gitx/refs.go`, a ref reader that answers a ref's hash from the git dir's loose ref files, then `packed-refs`, following symbolic refs up to git's own depth of 5. It declines to answer for the reftable backend, per-worktree refs, revision expressions, malformed ref names or contents, and unreadable files, so the caller asks git instead.
- `RefHash` reads the files first and falls back to `git rev-parse --verify --quiet`; a missing `HEAD` also falls back because a plain repo always has one. `Head`, `Worktree.Head`, and `refExists` inherit that path.
- `CurrentBranch` reads the `HEAD` symref and returns its `refs/heads/` suffix, or "" for a detached HEAD, without starting git.
- `Repo` memoizes one `rev-parse --git-dir --git-common-dir` call as `gitDirs`, which replaces the old `commonDir` memo; `CommonDir` reads the same memo and keeps its one-call budget.
- Added `refs_test.go`, a differential test against `git rev-parse --verify --quiet` over loose refs, packed refs, a loose ref shadowing a packed one, a detached HEAD, a symbolic HEAD to an unborn branch, a linked worktree's own HEAD, a ref moved by another git process between two reads, and a ref deleted after packing. The reftable case proves the fallback and skips on a git that lacks it; a per-worktree ref proves that guard too. Every file-backend read asserts zero git processes after the dirs memo is warm.

### Task 7: Lower the `gitx` and run-level budgets to the new counts, and note the narrowed shell-out rule in the `gitx` package doc

- Lowered `runGitBudget` in `internal/orchestrate/budget_test.go` from 75 to 65, the count the ref reader left behind.
- Lowered the `ChangedFiles` budget in `internal/gitx/budget_test.go` from 4 to 3, and added budgets for the new ref path: `CommonDir` resolves both git dirs in one call, and a warm `RefHash` starts no git process.
- Noted the narrowed shell-out rule in the `gitx` package doc: ref reads use the plain files layout and fall back to git for any other layout.

### Phase 4: Add the -short tier and the scoped whole-run check

Tasks:

- [x] Add a new `internal/testkit` package with `WholeRun`, call it from orchestrate's run project helper and from each cli whole-flow test, and add "whole-run test" to `GLOSSARY.md`
- [x] Add the `test-runs` check to `good-vibes.toml` with the run-loop `paths`, and add the guard test that ties `WholeRun` callers to that check

Phase totals: 2 checkpoints, 7m47s, $0.10, 3645475 input / 35903 output / 3528626 cache read / 0 cache write tokens

Checkpoints: task-8, task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Add a new `internal/testkit` package with `WholeRun`, call it from orchestrate's run project helper and from each cli whole-flow test, and add "whole-run test" to `GLOSSARY.md`

- Added `internal/testkit` with `WholeRun`, which skips the calling test under `-short` and names the scoped `test-runs` check in its skip message.
- Called it from orchestrate's `newRunProjectWithDesign`, so every whole-run test in that package is marked through the shared project helper.
- Marked the cli whole-flow tests found by the baseline run: every `TestPR*` publishing flow, the whole implement flows over 1 s (`TestImplementShipsThroughTheLandHook`, `TestImplementStartsWhenDependencyClosed`, `TestImplementResumeChecksMainTreeDependencies`, `TestImplementWarnsAboutAPairWithoutATerminal`, `TestImplementStartRiskFinalOverlay`, `TestImplementResumePreviewFinalWorkerMatchesRun`, `TestImplementResumeFinalGateWithMaxRoundsNoPick`), `TestShipResyncsMovedBaseBeforeMerge`, and the two PR refusal tests under 1 s that drive the same flow.
- Added "Whole-run test" to `GLOSSARY.md` with the definition and the `-short`/`test-runs` behavior.

### Task 9: Add the `test-runs` check to `good-vibes.toml` with the run-loop `paths`, and add the guard test that ties `WholeRun` callers to that check

- Added the `test-runs` check to `good-vibes.toml`: `run = "go test ./internal/orchestrate/ ./internal/cli/"`, with `paths` covering orchestrate, cli, gitx, gate, ship, implement, runner, harness, closing, and publish, plus `go.mod` and `go.sum`.
- Added `internal/testkit/whole_run_test.go`, whose real test scans the module's `_test.go` files for `testkit.WholeRun(` and fails when a calling package is absent from the check's `run` or a calling file is not covered by its `paths`.
- Skips `internal/testkit` itself as the marker package, and pins `internal/cli` and `internal/orchestrate` in the real test so a scan that finds nothing cannot pass for the wrong reason.
- Added fixture tests for a package missing from `run`, a package missing from `paths`, a fully covered package, and the marker package.
- Verified `go test ./internal/testkit/` (with and without `-short`), the check's own `go test ./internal/orchestrate/ ./internal/cli/`, `good-vibes check fast-tests`, `good-vibes verify docs`, and narrow lint.

### Phase 5: Merge duplicate whole-run tests

Tasks:

- [x] Merge whole-run tests in orchestrate that share one run path into one run with a subtest per former test, and list every merge in the handoff
- [x] Do the same for cli whole-flow tests, and record the before-and-after suite timings and git counts in the handoff

Phase totals: 2 checkpoints, 12m31s, $0.23, 11794507 input / 76284 output / 11548446 cache read / 0 cache write tokens

Checkpoints: task-10, task-11 Review fixes: 0 Integration checks: 0

#### Done

### Task 10: Merge whole-run tests in orchestrate that share one run path into one run with a subtest per former test, and list every merge in the handoff

- Merged 16 orchestrate whole-run tests into 5 runs, each with one subtest per former test name:
  - `TestRunDefaultFlow` ← `TestRunSkipsNotesForDocsNoneTasks`, `TestRunRecordsChangeCopy`, `TestRunWithoutFinalSettingsSkipsFinalGate`, `TestRunSkipsDocsNoneTasks`, `TestRunAssemblesPhaseHandoff`, `TestRunVerifyLogsAreNamedByStep`, `TestRunCheckpointCarriesPhaseHandoffs`.
  - `TestRunFirstReviewIssueFlow` ← `TestRunIssueThenApprove`, `TestRunWorkerSessionsAreTaskScoped`, `TestRunReviewerSessionsAreTaskScoped`.
  - `TestRunFinalGateFixFlow` ← `TestRunFinalGateFixRoundWritesFinalCheckpoint`, `TestRunFinalGateCapturesCommitNote`.
  - `TestRunParallelGroupIntegrationFlow` ← `TestRunParallelGroupIntegratesConflict`, `TestRunParallelGroupIntegrationCapturesCommitNote`.
  - `TestRunFinalGateVerifyFlow` ← `TestRunFinalGateApprovesWhenVerifyPasses`, `TestRunWritesSummaryForDoneRun` (the summary test moved from `summary_test.go` into `run_test.go`).
- Each merged test drives its run once with the union of the former fixtures, then keeps every distinct assertion in its own parallel `t.Run`; only the duplicated `require.NoError`/`Done` prelude moved to the parent.
- `go test ./internal/orchestrate/` on this machine: 45.4 s before, 36.9–40.7 s after across runs. `go test -short ./internal/orchestrate/` is about 2 s, and every merged test skips under `-short` through `testkit.WholeRun`.

### Task 11: Do the same for cli whole-flow tests, and record the before-and-after suite timings and git counts in the handoff

- Merged four cli whole-flow tests into two runs, each keeping every former test name as a subtest:
  - `TestPRReplayPublishesCheckpoints` ← `TestPRReplaysCheckpointsBeforePublishing` (moved from `land_test.go`) and
    `TestPRSinglePublishReplayCleanupAndRevisionAwareBody`. One two-checkpoint project now runs the dry-run and one real
    `pr`, then asserts the replay ordering, remote branch, worktree cleanup, dry-run side effects, and the
    revision-aware body.
  - `TestPRPublishesDoneRun` ← `TestPRLiveADRLinkAfterClose` and `TestPRWarnsWhenSquashDropsTheRecord`. One `pr` on a
    done run whose branch is already merged now asserts both the live ADR links and the single squash warning.
- Kept every whole-run implement test separate. Each differs in a config value, an injected failure, or a resume point,
  which the design's merge rule excludes.
- Recorded the before-and-after numbers below.

### Suite measurements on this machine

Task 11 (cli only):

| Measurement | Before this task | After this task |
| --- | --- | --- |
| `go test -count=1 ./internal/cli/` wall | 9.32 s | 8.77 s |
| `internal/cli` git processes (counting shim) | 3,398 | 3,317 |

Whole change (baseline from the design vs the current tree):

| Measurement | Baseline | Current |
| --- | --- | --- |
| `go test -count=1 ./...` wall | 100 s | 48.67 s |
| `go test -short -count=1 ./...` wall | 11 s (prototype) | 13.0 s |
| `internal/orchestrate` git processes | 27,519 | 20,911 |
| `internal/orchestrate` package time | 45.4 s before phase 5 | 36.9–40.7 s after task 10 |

Raw `assert`/`require` calls across `publish_test.go` and `land_test.go` stay at 173. The replay merge adds a commit-count
and a checkpoint-content check to cover the union fixture, so the moved assertions plus the new ones match the deleted
tests exactly.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/implement-sessions.md — still true: the pre-check section describes order, timeouts, and failure handling; the injectable clock changes no behavior it states. (claude@claude-opus-5-5)
- docs/concepts/orchestrated-runs.md — still true: it describes the gate's fixing and reading checks and the may-touch policy, not the internal `git status` snapshots, the worker turn's tree, or how `gitx` resolves refs. (claude@claude-opus-5-5)
- docs/reference/commands.md — still true: the cli diff touches only tests (whole-run markers, merged `pr` tests, a fake discovery catalog); no command, flag, or output changed. (claude@claude-opus-5-5)
- docs/reference/run-state.md — still true: the run record, blocker fields, and read model are unchanged. `turnResult.before` and the change-copy hashes keep their saved shape. (claude@claude-opus-5-5)
