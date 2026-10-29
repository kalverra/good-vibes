# Phase 1: Fast check

## Done

- Added `check.Options.Fast`. It skips the git-based stale scan and the generated index warning; change
  structure, the Docs rule, and doc lint still run.
- Added `check --fast` with help text that names what is skipped.
- Added a test that the index warning appears in a full run and not in a fast one.

## Deviations

- None.

## Open issues

- `check --fast` can still scan the whole docs tree. That is cheap next to the git log scan, so it stays.

## Files touched

- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/check.go`
- `docs/reference/commands.md`

## Next-phase notes

- The hook snippets can use `check --fast` for commit and `check` for push.
