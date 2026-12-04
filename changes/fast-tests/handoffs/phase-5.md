# Phase 5: Phase 5: Merge duplicate whole-run tests

## Done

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

## Deviations

### Task 10

- The design listed the `*ResumesWithMaxRoundsOverride` variants as candidates. Their projects, configs, and resume points differ (`MaxRounds`, cadence, and which stage stops), so the design's own rule keeps them separate; no merge was possible.
- `TestRunParallelGroupIntegrationFlow` keeps the integration note write from `TestRunParallelGroupIntegrationCapturesCommitNote`. That side effect does not change the run path, and the conflict assertions still hold with the note present.
- `TestRunFinalGateVerifyFlow` lives in `run_test.go` while one former test came from `summary_test.go`; both files are in the same package, so the assertions kept their helpers.
- Raw `assert`/`require` calls drop by the duplicated setup checks (one `NoError` and one `Done` per merged run); every assertion about the run's behavior is preserved verbatim.

### Task 11

- The design listed `TestImplement*` as a merge candidate family. None qualified under its own rule: the six whole-run
  implement tests each change a config value (`pair`, risk overlay, ship mode, `max_rounds`), inject a failing adapter,
  or resume at a different point, so each is its own run.
- The replay merge uses the two-checkpoint fixture rather than the single-checkpoint one, because the two-checkpoint
  project already carried the union of both former setups. The dry-run happens once in the parent so both subtests can
  assert its state without racing the publish.

## Open issues

### Task 10

- Remaining same-design candidates were left alone because their fakes differ beyond assertions: `TestRunParallelGroupWithOneTeamHasNoSiblingRule` loops over two team counts, `TestRunParallelGroupRunsLanesAtOnce` synchronizes lanes, and the various `*StopsWhen*VerifyFailsRunOut`/`*RepeatedVerifyFailure` pairs exercise different stop conditions.
- `TestRunStopsWhenReviewerBlocks` and `TestRunSavesBlockedReviewStep` share the same first run but one resumes, so the design keeps them separate.

### Task 11

- `TestPRPublishesDoneRun` now always runs `pr` after merging the branch into `main`. The squash warning is emitted before
  the plan, so it does not depend on the branch state, but a future change that skips already-merged branches would break
  both subtests together.
- The cli whole-run set is now 15 tests (down from 17). Remaining pairs such as `TestPRCurrentUses...` /
  `TestPRCurrentRefuses...` still drive different commands or branch states, so they stay separate.

## Next-phase notes

### Task 10

- Task 11 does the same merge pass for the cli whole-flow tests and records the final before-and-after suite timings and git counts.
- Newly merged parents live in `run_test.go`; keep new whole-run tests in `internal/orchestrate` so the `test-runs` paths still cover them.

### Task 11

- The full suite now runs in 48.67 s against the 100 s baseline, well past the proposal's one-third target. The closeout
  should quote the table above.
- If another cli whole-run test is added, keep it in `internal/cli` and mark it with `testkit.WholeRun` so the
  `test-runs` guard and check still cover it.

## Files touched

- `internal/cli/land_test.go`
- `internal/cli/publish_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/summary_test.go`

## Run log

- Mode: 
- Checkpoints: task-10, task-11
- Verify: verify passed: lint 1.4s, test 10.6s, tidy 0s; skipped: gv-fix (no matching files), markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 1
