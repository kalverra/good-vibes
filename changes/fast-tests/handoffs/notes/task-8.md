# Task 8 note

## Done

- Added `internal/testkit` with `WholeRun`, which skips the calling test under `-short` and names the scoped `test-runs` check in its skip message.
- Called it from orchestrate's `newRunProjectWithDesign`, so every whole-run test in that package is marked through the shared project helper.
- Marked the cli whole-flow tests found by the baseline run: every `TestPR*` publishing flow, the whole implement flows over 1 s (`TestImplementShipsThroughTheLandHook`, `TestImplementStartsWhenDependencyClosed`, `TestImplementResumeChecksMainTreeDependencies`, `TestImplementWarnsAboutAPairWithoutATerminal`, `TestImplementStartRiskFinalOverlay`, `TestImplementResumePreviewFinalWorkerMatchesRun`, `TestImplementResumeFinalGateWithMaxRoundsNoPick`), `TestShipResyncsMovedBaseBeforeMerge`, and the two PR refusal tests under 1 s that drive the same flow.
- Added "Whole-run test" to `GLOSSARY.md` with the definition and the `-short`/`test-runs` behavior.

## Deviations

- The design's baseline set is tests over 1 s. I also marked `TestPRCurrentRefusesTheBaseBranch` and `TestPRRefusesStoppedRunWithoutPushingOrDeletingCheckpoints`, which measured just under 1 s but drive the same whole PR flow. Other whole-flow tests under the threshold stay unmarked, so `-short` still runs them.
- `TestRunGitBudget` now skips under `-short` because it uses `newRunProjectWithDesign`. This follows the definition, since it drives a whole orchestrated run; the `test-runs` check must include `./internal/orchestrate/`.

## Open issues

- `testkit.WholeRun` names the `test-runs` check before that check exists. Task 9 adds it to `good-vibes.toml`.
- The cli skip list is a judgement about what counts as a whole flow. Print-only, preview-only, resume-validation, and body-rendering tests stay unmarked even when their setup builds a run.

## Next-phase notes

- Task 9's guard should treat `internal/testkit` as the marker package, not a package that calls `WholeRun`. Its fixture package is the caller to scan for.
- The `test-runs` `run` list needs `./internal/orchestrate/` and `./internal/cli/`; its `paths` should cover the run-loop packages named in the design.
- `TestRunGitBudget` is marked through the helper, so it only runs in the test-touching and final gates.

## Commit

test(testkit): mark whole-run tests

Whole-run tests dominate task-gate wall time even though most changes cannot break them. Marking them lets the `-short` gate skip them while the scoped `test-runs` check still exercises them for run-loop changes.
