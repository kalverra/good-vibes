# Phase 1: Config and the command seam

## Done

- Added `implement.runner` (`headless` or `herdr`) and `implement.herdr_split` (`right` or `down`). Both validate
  on load, and the embedded defaults name the values.
- Added `harness.Command` and `harness.Starter`. Claude, OpenCode, and Antigravity share their argv helpers between
  `Run` and a new `Start`, which builds an interactive command with no prompt.
- `harness.Request` carries the orchestrated role and a resume-pending flag. `harness.Result` can report a blocked
  turn and the agent to look at. Headless adapters leave both unset.
- Tests cover the defaults, both validations, and every adapter's start command, including the OpenCode read-only
  agent error and the generic adapter's lack of `Starter`.

## Deviations

- None.

## Open issues

- `Start` forces interactive mode, so a request copied from a batch turn still launches a terminal session.

## Files touched

- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/config/config_test.go`
- `internal/harness/harness.go`
- `internal/harness/claude.go`
- `internal/harness/opencode.go`
- `internal/harness/agy.go`
- `internal/harness/harness_test.go`
- `changes/herdr-runner/design.md`

## Next-phase notes

- The Herdr runner can wrap any adapter that implements `Starter`. `generic` is the one unsupported harness.
- `Request.Role` is the stable role key, not the session key: `worker`, `reviewer-1`, and so on.
