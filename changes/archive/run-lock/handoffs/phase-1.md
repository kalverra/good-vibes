# Phase 1: Add the claim

## Done

- `internal/orchestrate/lock.go` holds `Lock`, `LockOwner`, and `ErrLocked`.
- `internal/orchestrate/lock_unix.go` takes a non-blocking exclusive `flock` on
  `.good-vibes/runs/<slug>.lock`, writes the owner in place, and explains a refusal with pid, host, and start
  time.
- `internal/orchestrate/lock_other.go` keeps non-Unix builds compiling.
- `internal/orchestrate/lock_test.go` covers a refused second claim, release and re-acquire, a leftover claim
  file, and an unsafe slug.

## Deviations

- `Release` unlocks with `LOCK_UN` before closing. A close alone released the claim when a single test ran, but
  under the parallel suite the claim was still held right after close on macOS. The explicit unlock makes the
  release deterministic and is the reason `Release` lives in `lock_unix.go`.
- The design said the file records pid, host, and start time. The tests also assert that a leftover file's
  contents are replaced by the new owner.

## Open issues

- The claim is still invisible from `Start`; phase 2 wires it in.

## Files touched

- `internal/orchestrate/lock.go`
- `internal/orchestrate/lock_unix.go`
- `internal/orchestrate/lock_other.go`
- `internal/orchestrate/lock_test.go`
- `changes/run-lock/design.md`

## Next-phase notes

- `Start` takes the claim after the repository checks and before `Store.Unfinished`. The defer must cover the
  stop and error paths, not just success.
- A fabricated `running` state with no live claim still reaches the old "already running" message, so
  `TestRunRejectsSecondRun` keeps its meaning.
