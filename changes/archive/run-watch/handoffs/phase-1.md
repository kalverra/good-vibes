# Phase 1: Snapshot

## Done

- `Run.Verify` records `passed` or `failed: <reason>` after each verify. The next state save persists it.
- `Store.List` exposes every run, oldest first, for the no-slug lookup.
- `ParseVerdict` is exported. The watcher reads review files through the same parser the loop uses.
- Added `internal/watch` with `Snapshot`, `Review`, and `Load`:
  - The design comes from the run worktree, falling back to the main tree.
  - The log tail is the newest `.log` by modification time, limited to the requested line count.
  - The newest `review-*` or `handoff-*` verdict is parsed; a malformed one is marked broken, not treated as an
    error.
  - A missing design, log, or review leaves that part empty. A missing run or a run that belongs to another
    slug is an error.
- Tests cover a running run with a log and a review, stopped and done states, newest-run lookup, a missing run,
  the wrong slug, a missing design, a broken review, a directory named like a log, and the tail limit.

## Deviations

- `Load` takes a run id rather than always taking the newest. The command resolves the run once and follows that
  id, so a second run for the same slug cannot change what is on screen mid-watch.

## Open issues

- `Run.Verify` is only as fresh as the last state save. It is labelled as the last recorded verify.
- A review file is visible only after the binary archives it, so a review in progress has no entry.

## Files touched

- `internal/orchestrate/state.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/review.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`
- `internal/watch/watch.go`
- `internal/watch/watch_test.go`
- `changes/run-watch/design.md`

## Next-phase notes

- `Render` is pure, so the command only has to poll, clear, and write frames.
- The Snapshot already carries everything the frame needs; do not read files in the render path.
