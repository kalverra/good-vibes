# Phase 1: Name a run in the store and the loop

## Done

- `Store.Runs(slug)` returns the runs for one change, oldest first.
- `Store.Find(slug, id)` loads one run, rejects a run from another change, and reports the runs that do exist
  when the id is missing. `Load` now rejects an unsafe id, which also covers `watch`.
- `Options.RunID` implies resume and loads through `Find`; the newest-run path is unchanged.
- Tests cover the store lookups and a resume of the older of two runs.

## Deviations

- A missing id with other runs present returns a plain error that lists them, not `ErrNoRun`. `ErrNoRun` stays
  the "this change has never run" signal, which is what `Start` turns into the "start with `--mode`" hint. The
  `Find` comment says so.

## Open issues

- The CLI does not expose the id yet; phase 2 does.

## Files touched

- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `changes/run-select/design.md`

## Next-phase notes

- The lock is taken before the run lookup, so `--run` cannot race a live run.
- `watch` resolves its run in `resolveWatchRun`; it can pass the id through to `watch.Load`, which already
  checks slug membership.
