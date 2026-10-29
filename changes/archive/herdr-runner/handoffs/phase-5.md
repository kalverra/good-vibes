# Phase 5: Blocked startup

## Done

- `harness.Result` gained `Prompted`. A Herdr turn that blocks before its prompt is submitted reports
  `Blocked` with `Prompted: false`.
- `agent start` returning `agent_not_ready` is now a blocked startup, not a failure. The pane and agent stay, so a
  person can answer the dialog.
- Orchestrate records `Run.Pending` only when the prompt was in flight. A blocked startup clears any stale pending
  marker, so the next resume sends the prompt instead of treating the turn as finished.
- The Herdr client reads error envelopes from stderr as well as stdout. A missing agent arrives as JSON on stderr
  with a non-zero exit, which the first dogfood exposed.
- `agent read` returns plain text, not JSON. The client now writes that text straight to the turn transcript, which
  the first dogfood exposed when the transcript was skipped with a warning.
- Tests cover a blocked startup, a resumed startup without a pending marker, and stderr error envelopes.

## Deviations

- The dogfood ran an older binary for its first two attempts, so the recorded run log shows the failures that led
  to these fixes. The final attempt resumed with the fixed binary and finished both tasks.

## Open issues

- A block that happens after `agent prompt` is accepted but before Herdr reports the prompt as submitted is still
  treated as prompted. Herdr's API does not expose a finer boundary.
- The transcript is read after the turn. If the pane clears its scrollback, the tail can be short.

## Files touched

- `internal/harness/harness.go`
- `internal/runner/runner.go`
- `internal/runner/client.go`
- `internal/runner/runner_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/run_test.go`
- `docs/guides/herdr.md`
- `docs/concepts/orchestrated-runs.md`
- `changes/herdr-runner/design.md`

## Next-phase notes

- The dogfood change `herdr-agent-list` is on `gv/herdr-agent-list` and adds a "Find the agents" section to the
  guide. Merge it before closing the runner change so the guide edits are contiguous.
