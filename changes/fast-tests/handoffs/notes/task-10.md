# Task 10 note

## Done

- Merged 16 orchestrate whole-run tests into 5 runs, each with one subtest per former test name:
  - `TestRunDefaultFlow` ← `TestRunSkipsNotesForDocsNoneTasks`, `TestRunRecordsChangeCopy`, `TestRunWithoutFinalSettingsSkipsFinalGate`, `TestRunSkipsDocsNoneTasks`, `TestRunAssemblesPhaseHandoff`, `TestRunVerifyLogsAreNamedByStep`, `TestRunCheckpointCarriesPhaseHandoffs`.
  - `TestRunFirstReviewIssueFlow` ← `TestRunIssueThenApprove`, `TestRunWorkerSessionsAreTaskScoped`, `TestRunReviewerSessionsAreTaskScoped`.
  - `TestRunFinalGateFixFlow` ← `TestRunFinalGateFixRoundWritesFinalCheckpoint`, `TestRunFinalGateCapturesCommitNote`.
  - `TestRunParallelGroupIntegrationFlow` ← `TestRunParallelGroupIntegratesConflict`, `TestRunParallelGroupIntegrationCapturesCommitNote`.
  - `TestRunFinalGateVerifyFlow` ← `TestRunFinalGateApprovesWhenVerifyPasses`, `TestRunWritesSummaryForDoneRun` (the summary test moved from `summary_test.go` into `run_test.go`).
- Each merged test drives its run once with the union of the former fixtures, then keeps every distinct assertion in its own parallel `t.Run`; only the duplicated `require.NoError`/`Done` prelude moved to the parent.
- `go test ./internal/orchestrate/` on this machine: 45.4 s before, 36.9–40.7 s after across runs. `go test -short ./internal/orchestrate/` is about 2 s, and every merged test skips under `-short` through `testkit.WholeRun`.

## Deviations

- The design listed the `*ResumesWithMaxRoundsOverride` variants as candidates. Their projects, configs, and resume points differ (`MaxRounds`, cadence, and which stage stops), so the design's own rule keeps them separate; no merge was possible.
- `TestRunParallelGroupIntegrationFlow` keeps the integration note write from `TestRunParallelGroupIntegrationCapturesCommitNote`. That side effect does not change the run path, and the conflict assertions still hold with the note present.
- `TestRunFinalGateVerifyFlow` lives in `run_test.go` while one former test came from `summary_test.go`; both files are in the same package, so the assertions kept their helpers.
- Raw `assert`/`require` calls drop by the duplicated setup checks (one `NoError` and one `Done` per merged run); every assertion about the run's behavior is preserved verbatim.

## Open issues

- Remaining same-design candidates were left alone because their fakes differ beyond assertions: `TestRunParallelGroupWithOneTeamHasNoSiblingRule` loops over two team counts, `TestRunParallelGroupRunsLanesAtOnce` synchronizes lanes, and the various `*StopsWhen*VerifyFailsRunOut`/`*RepeatedVerifyFailure` pairs exercise different stop conditions.
- `TestRunStopsWhenReviewerBlocks` and `TestRunSavesBlockedReviewStep` share the same first run but one resumes, so the design keeps them separate.

## Next-phase notes

- Task 11 does the same merge pass for the cli whole-flow tests and records the final before-and-after suite timings and git counts.
- Newly merged parents live in `run_test.go`; keep new whole-run tests in `internal/orchestrate` so the `test-runs` paths still cover them.

## Commit

test(orchestrate): merge duplicate whole-run tests

Several orchestrate tests each rebuilt the same project and drove the same run only to assert a different field or file. Sharing the run cuts repeated setup and git work without dropping any assertion.
