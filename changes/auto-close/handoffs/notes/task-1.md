# Task 1

## Done

- Added `AutoClose bool` (`toml:"auto_close"`) to `config.CloseoutConfig` in `internal/config/config.go` and set `auto_close = true` under `[implement.closeout]` in `internal/config/defaults.toml`.
- Added default, key-list, and override assertions for `implement.closeout.auto_close` in `internal/config/config_test.go`.
- Added `ClosePending`, `CloseDone`, `CloseSkipped`, `CloseFailed`, `CloseState`, `Run.Close`, `Checkpoint.Close`, and `CloseLine(run *Run)` to `internal/orchestrate/state.go`.
- Added `TestCloseStateRoundTrip` and `TestCloseLine` to `internal/orchestrate/state_test.go`.

## Deviations

None.

## Open issues

- None. `docs/reference/config.md` will need to be regenerated/updated in the docs phase (or when `docgen` runs) to include `implement.closeout.auto_close`.

## Next-phase notes

- `CloseLine` formats `CloseDone` with `ADRPath` as `closed (<adr_path>)`, `CloseSkipped` with `Reason` as `skipped (<reason>)`, and `CloseFailed` with `Reason` as `failed (<reason>)`, omitting the parenthetical when the detail string is empty.

## Commit

Add auto_close config and CloseState to run state

Record whether a finished orchestrated run should auto-close its change
folder into a decision ADR before landing, and persist the close step's
outcome and checkpoint marker in run state.
