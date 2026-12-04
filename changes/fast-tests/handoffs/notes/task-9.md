# Task 9 note

## Done

- Added the `test-runs` check to `good-vibes.toml`: `run = "go test ./internal/orchestrate/ ./internal/cli/"`, with `paths` covering orchestrate, cli, gitx, gate, ship, implement, runner, harness, closing, and publish, plus `go.mod` and `go.sum`.
- Added `internal/testkit/whole_run_test.go`, whose real test scans the module's `_test.go` files for `testkit.WholeRun(` and fails when a calling package is absent from the check's `run` or a calling file is not covered by its `paths`.
- Skips `internal/testkit` itself as the marker package, and pins `internal/cli` and `internal/orchestrate` in the real test so a scan that finds nothing cannot pass for the wrong reason.
- Added fixture tests for a package missing from `run`, a package missing from `paths`, a fully covered package, and the marker package.
- Verified `go test ./internal/testkit/` (with and without `-short`), the check's own `go test ./internal/orchestrate/ ./internal/cli/`, `good-vibes check fast-tests`, `good-vibes verify docs`, and narrow lint.

## Deviations

- The design says the guard fails when a caller is "missing from the check's `run` or `paths`". I read that as both requirements: the package must be in `run` and its test file must match `paths`.
- The path check matches the calling `_test.go` file rather than only its package directory, which is slightly stronger than the design's package-level wording.
- `quick` is the same placeholder as the existing `test` check (`go test ./path/to/pkg/`); the design did not specify one.

## Open issues

- The `test-runs` paths list follows the design and excludes `internal/testkit`, so a change to `WholeRun` alone does not rerun whole-run tests.
- The scan is a literal `testkit.WholeRun(` match. A future alias or wrapper that hides the call would evade the guard.
- `test-runs` overlaps the packages the `test` check already runs with `-short`. They run in parallel and share Go's test cache, so the cost is the non-skipped tests plus cache misses.

## Next-phase notes

- Phase 5 merges do not need config edits while whole-run tests stay in `internal/orchestrate` and `internal/cli`; moving one to a new package will make the guard fail until that package is added to both `run` and `paths`.
- Measured on this machine: `go test ./internal/orchestrate/` 45.4s and `go test ./internal/cli/` 15.1s, so the check adds about a minute only when its paths match.
- `go test -short ./internal/testkit/` still runs the guard; it is a normal unit test, not a whole-run test.

## Commit

test(verify): add scoped whole-run gate check

The task gate runs with `-short`, which now skips every whole-run test, so a run-loop regression could wait until the final gate. This check reruns them whenever a change touches the packages those flows exercise.
