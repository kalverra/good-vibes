# Phase 1: Phase 1: Suppress Herdr sender tags on orchestrator sends

## Done

### Task 1: Pass `--no-notify` on `hc run` in `coreHost.startWith` (`internal/runner/core.go`), add…

- Added `--no-notify` to the `hc run` argument list in `coreHost.startWith`, so child agents no longer cause herdr-core to type parent notes into the run terminal.
- Added `envWithout` and a small `hcEnviron` selector; `execHC` now strips `HC_TERMINAL_ID` for `hc send` and `hc wait` while keeping it for `run`, `get`, `read`, `kill`, `rm`, `ls`, `label`, and empty arg lists.
- Added unit tests for the `--no-notify` flag, for `envWithout` removing every matching entry, and for the per-command `HC_TERMINAL_ID` strip/preserve decision.
- Updated the two existing exact-argument `hc run` assertions.

## Deviations

### Task 1

None. The environment decision lives in `hcEnviron` so the send/wait branch is testable without spawning `hc`; `envWithout` keeps the signature the design named.

## Open issues

None.

## Next-phase notes

### Task 1

- `hc run --help` on this machine confirms `--no-notify` is supported.
- Phase 2 owns the reviewer prompt reordering and must leave the Go template fields populated even though the embedded templates stop rendering them.

## Files touched

- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/runner/core.go`
- `internal/runner/core_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 1.4s, lint 8s, markdown changed: docs/reference/config.md, docs/reference/run-state.md, test 1m26.9s, test-runs 1m39.4s, tidy 0s, docs 500ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
