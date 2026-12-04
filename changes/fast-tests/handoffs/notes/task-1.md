# Task 1 note

## Done

- `newHarness` now defaults `discover` to a fixed catalog with `claude` and `opencode`, so no cli test probes an installed harness binary.
- Tests that set their own `discover` still override the default.
- `go test -count=1 ./internal/cli/` passes, and with failing `agy`/`opencode` stubs first on `PATH` the stubs record no calls.

## Deviations

None.

## Open issues

The repo's `conventional-commits` ADR had broken relative links after the area-folder move and a duplicate "Alternatives considered" heading. Corrected them in place so the repo-wide markdown check passes.

## Next-phase notes

The fake catalog is the default only for the cli test harness. Tests that assert specific installed harnesses or models still set their own hook. Other packages do not use this helper.

## Commit

test(cli): fake model discovery in the CLI harness

Keep cli tests from starting installed agent binaries during model discovery, which makes the suite hermetic and avoids the process cost.
