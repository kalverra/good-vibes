# Phase 4: Phase 4: Add the -short tier and the scoped whole-run check

## Done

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

## Deviations

### Task 8

- The design's baseline set is tests over 1 s. I also marked `TestPRCurrentRefusesTheBaseBranch` and `TestPRRefusesStoppedRunWithoutPushingOrDeletingCheckpoints`, which measured just under 1 s but drive the same whole PR flow. Other whole-flow tests under the threshold stay unmarked, so `-short` still runs them.
- `TestRunGitBudget` now skips under `-short` because it uses `newRunProjectWithDesign`. This follows the definition, since it drives a whole orchestrated run; the `test-runs` check must include `./internal/orchestrate/`.

### Task 9

- The design says the guard fails when a caller is "missing from the check's `run` or `paths`". I read that as both requirements: the package must be in `run` and its test file must match `paths`.
- The path check matches the calling `_test.go` file rather than only its package directory, which is slightly stronger than the design's package-level wording.
- `quick` is the same placeholder as the existing `test` check (`go test ./path/to/pkg/`); the design did not specify one.

## Open issues

### Task 8

- `testkit.WholeRun` names the `test-runs` check before that check exists. Task 9 adds it to `good-vibes.toml`.
- The cli skip list is a judgement about what counts as a whole flow. Print-only, preview-only, resume-validation, and body-rendering tests stay unmarked even when their setup builds a run.

### Task 9

- The `test-runs` paths list follows the design and excludes `internal/testkit`, so a change to `WholeRun` alone does not rerun whole-run tests.
- The scan is a literal `testkit.WholeRun(` match. A future alias or wrapper that hides the call would evade the guard.
- `test-runs` overlaps the packages the `test` check already runs with `-short`. They run in parallel and share Go's test cache, so the cost is the non-skipped tests plus cache misses.

## Next-phase notes

### Task 8

- Task 9's guard should treat `internal/testkit` as the marker package, not a package that calls `WholeRun`. Its fixture package is the caller to scan for.
- The `test-runs` `run` list needs `./internal/orchestrate/` and `./internal/cli/`; its `paths` should cover the run-loop packages named in the design.
- `TestRunGitBudget` is marked through the helper, so it only runs in the test-touching and final gates.

### Task 9

- Phase 5 merges do not need config edits while whole-run tests stay in `internal/orchestrate` and `internal/cli`; moving one to a new package will make the guard fail until that package is added to both `run` and `paths`.
- Measured on this machine: `go test ./internal/orchestrate/` 45.4s and `go test ./internal/cli/` 15.1s, so the check adds about a minute only when its paths match.
- `go test -short ./internal/testkit/` still runs the guard; it is a normal unit test, not a whole-run test.

## Files touched

- `GLOSSARY.md`
- `good-vibes.toml`
- `internal/cli/implement_test.go`
- `internal/cli/land_test.go`
- `internal/cli/publish_test.go`
- `internal/cli/ship_resync_test.go`
- `internal/orchestrate/run_test.go`
- `internal/testkit/testkit.go`
- `internal/testkit/whole_run_test.go`

## Run log

- Mode: 
- Checkpoints: task-8, task-9
- Verify: verify passed: gv-fix 500ms, lint 1.5s, test 3.7s, tidy 0s, docs reused; skipped: markdown (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
