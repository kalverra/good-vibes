# Phase 2: Hold the claim for a run

## Done

- `orchestrate.Start` takes the claim after the repository checks and before it loads or creates a run, and
  releases it on every return path.
- A live second start fails with `ErrLocked` and the owner's pid, host, and start time.
- `TestRunRefusesSecondLiveRun` holds a worker turn open, starts a second run, and checks the refusal; it also
  checks that the claim is free after the first run finishes.
- `TestRunReleasesClaimWhenStopped` covers the stop path.
- `docs/concepts/orchestrated-runs.md` describes the claim and the limits section no longer says there is no
  lock file. `docs/reference/commands.md` names the one-driver rule.

## Deviations

- None from the design. The release is explicit (`LOCK_UN` + close) for the reason in phase 1.
- `Start` keeps the `Store.Unfinished` messages unchanged, including "already running; use --resume" for a
  fabricated state with no live process. The lock error replaces that message only while a process drives the
  run, which is the case where resuming would race.

## Open issues

- The claim is advisory and per project copy, as documented. Another tool or another checkout is not stopped.

## Files touched

- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `changes/run-lock/design.md`

## Next-phase notes

- `run-select` also edits the top of `Start`. Take the lock before any run lookup so a named run cannot start
  while a live process holds the change.
- The claim message does not name the run id. With only one live run per change, the pid is enough.
