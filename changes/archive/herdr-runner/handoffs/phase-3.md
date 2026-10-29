# Phase 3: Orchestrate wiring

## Done

- `Run.Pending` records the role whose turn was blocked. It is saved with the stop, so `status` and `--resume` see it.
- `resolveAdapters` builds one Herdr runner per run when `implement.runner = "herdr"` and wraps the worker and each
  reviewer. Each reviewer gets a stable `reviewer-N` role.
- Every harness request now carries its role. On a resumed run, only the pending role sets `ResumePending`.
- A blocked worker or reviewer stops the run with the agent name and `--resume` in the reason. A successful turn
  clears the marker and saves it before the next step.
- A blocked reviewer stops the run after all reviewers finish, so one stop reason names the agent that needs a
  person. Sessions from reviewers that finished are kept.
- A new phase clears pending defensively.
- Added two orchestrate tests: a blocked worker and a blocked reviewer each stop, persist pending, resume with the
  flag set for that role only, and finish with pending cleared. The concept doc gained a Runners section.

## Deviations

- Reviewers still run with edit permissions, as in headless mode. They need to write the verdict file in the
  worktree, and the existing tree check resets anything else they touch.
- Pending is only cleared with a successful turn. A harness error leaves it alone.

## Open issues

- With several reviewers, the ones that finished before a peer blocked run again after the resume. Their work is
  read-only and cheap, but the transcripts show a second review round.
- A prompt that times out is not marked pending. The next resume sends it again, which can duplicate work if the
  agent was still running.

## Files touched

- `internal/orchestrate/state.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/run_test.go`
- `docs/concepts/orchestrated-runs.md`
- `changes/herdr-runner/design.md`

## Next-phase notes

- The Herdr guide still says the runner is a later milestone. Phase 4 replaces that section.
- `docs/reference/config.md` has no `implement.runner` or `implement.herdr_split` row yet.
