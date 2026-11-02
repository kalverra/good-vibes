# Phase 1 handoff

## Done

- Added `implement.Brief` with the change, next phase, next task, latest handoff, and done/total counts.
- Added `implement.Inspect`, which reuses the existing validation and writes nothing.
- Covered the brief in `internal/implement/implement_test.go`, including the all-done and invalid-design refusals.

## Deviations

None.

## Open issues

`Prepare` still validates separately when the session actually starts. That is intentional: the brief can go stale if a
person edits the change while the start screen is open, and the start then fails with the existing error.

## Files touched

- `internal/implement/implement.go`
- `internal/implement/implement_test.go`

## Next-phase notes

The start screen gets `Brief.Phase.Tasks` for the plan and `Brief.Next.Line` to mark the next unfinished task. The
latest handoff is optional, so the screen must handle `nil`.
