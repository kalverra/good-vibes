# Phase 3 fix notes

## Done

- Added a `gosec` suppression to the `writeFile` test helper in `internal/cli/uninstall_test.go`, matching the existing
  `appendFile` helper. `good-vibes verify lint` now passes with 0 issues.
- The uninstall fix from the previous round is unchanged: only the config spec in `planConfigFiles` normalizes the
  generated `min_version` line, so `managedFileItem` stays generic.
- The version and hand-raised-floor subtests still pin the config match, and `go test ./internal/cli/ -run TestUninstall`
  passes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The config match ignores only the generated `min_version` line, whether commented or active. Any other edit to
  `good-vibes.toml` still asks before removal.

## Commit

test(uninstall): silence gosec on fixture writer

gosec's path-traversal taint analysis flags the shared test fixture writer once a caller passes it a path it cannot
prove is fixed. The helper writes only under the test's temp directories, so it gets the same suppression the append
helper already uses.
