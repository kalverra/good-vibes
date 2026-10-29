# Phase 2: Run wiring

## Done

- Added `orchestrate.Options.Display` and `Environ`. A nil display builds the Herdr reporter.
- The runner reports at run start, before each task round, at phase changes, on stop, and on finish.
- The CLI passes the app environment, so tests and headless runs stay outside Herdr.
- Added success and stop tests with a fake display.

## Deviations

- The progress label shows `p<phase> t<task> r<round>` without a task total, because the display path has no
  TODO. The terminal log still names the task text.

## Open issues

- A resumed run starts a new reporter with no sequence. Omitting `--seq` is deliberate so Herdr never drops a
  resumed report as stale.

## Files touched

- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/cli/implement.go`
- `docs/concepts/orchestrated-runs.md`

## Next-phase notes

- The guide should separate display from the future Herdr runner.
