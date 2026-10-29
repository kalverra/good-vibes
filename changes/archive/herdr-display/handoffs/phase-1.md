# Phase 1: Reporter

## Done

- Added `internal/herdr` with `Event`, `Display`, and a reporter gated on `HERDR_ENV=1` and `HERDR_PANE_ID`.
- Progress writes a pane title, a working state label, and run tokens. Stop clears labels, marks the pane
  blocked, and raises a toast. Done marks the pane complete.
- Every text fits Herdr's 80-character cap, and a failure warns once without failing the run.
- Added tests for gating, each report shape, truncation, and failure.

## Deviations

- The reporter bounds each call with its own short timeout instead of taking the run context. A canceled run
  still gets its stop report.

## Open issues

- Herdr flag names could change. A changed command fails as a warning; the guide points at the CLI help.

## Files touched

- `internal/herdr/herdr.go`
- `internal/herdr/herdr_test.go`

## Next-phase notes

- Orchestrate can call `Progress`, `Stopped`, and `Done` without knowing Herdr's environment.
