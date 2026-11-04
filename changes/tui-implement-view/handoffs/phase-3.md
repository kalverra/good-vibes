# Phase 3 handoff

## Done

- Phase and final-gate rows in the master pane render as two lines: a truncated title, then a muted metadata line with
  the task badge and compact tier pills (`[mid] + [top]`).
- A subtle `───` divider separates the phases from the final gate.
- Agent cards in the detail pane render a primary identity line (`<harness> [<tier>] <model>`) and a muted telemetry
  line with provider, price, and quality score. The old `worker` / `reviewer 1` notes are gone.
- The task preview sits below its own divider and is headed `Phase Tasks (done/total)` for the selected phase.
- Added phase block, agent card, and metadata placement tests.

## Deviations

- The provider on the telemetry line is parsed from the model id's path prefix (for example `openai` in `openai/gpt-5`)
  because the catalog and pricing entries do not expose a separate provider field. Tier-only roles show no provider.
- The task preview counts come from the selected phase rather than the run total, which the header already shows.

## Open issues

- The header still wraps long metadata onto a second line below 70 columns. It stays readable, so this did not block the
  phase.

## Files touched

- `internal/tui/form.go`
- `internal/tui/tui_test.go`

## Next-phase notes

- Wire `startHints` to `formFocus` and drop the start-screen attribution now that the editor carries it.
