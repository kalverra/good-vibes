# Phase 2: Phase 2: Keep the final gate fresh

## Done

### Task 3: Set `GOFLAGS = "-count=1"` under `[implement.final.verify] env` in `good-vibes.toml`, and document in the config reference and `docs/concepts/orchestrated-runs.md` that Go's cache can answer a task gate, why the final gate pins `-count=1`, that the pin replaces an inherited `GOFLAGS`, and how to pin `TMPDIR` for a sandbox that blocks the sibling folder.

- `good-vibes.toml` pins `GOFLAGS = "-count=1"` under `[implement.final.verify] env`, with a comment saying the pin
  replaces an inherited `GOFLAGS` and must carry every flag the final gate needs.
- `docs/reference/config.md` adds an `implement.final.verify.env` key row, shows the pin in the final gate example, and
  explains under `env` that a pin replaces an inherited value, that Go's cache can answer a task gate, why the final
  gate pins `-count=1`, and that the final gate's pins apply after the profile.
- Both docs explain the sandbox escape: pin `TMPDIR` in `[implement.verify] env`, use a relative
  `TMPDIR = ".good-vibes/tmp"` when only the worktree is writable (accepting lost task-gate cache reuse), and pin `TMP`,
  `TEMP`, and `GOTMPDIR` the same way. The gate itself runs from the binary, outside the agent sandbox.
- `docs/concepts/orchestrated-runs.md` carries the same explanations in the run environment section, including that
  `[implement.final.verify] env` overrides a task pin of the same name.

## Deviations

### Task 3

- None.

## Open issues

### Task 3

- `internal/config/defaults.toml` still tells readers the env profile's temp paths live "inside the worktree". That
  comment went stale in task 1 and is what `good-vibes init` writes into new projects. It was outside this task's named
  files, so it is left for a later pass.
- The final gate's pin drops any inherited `GOFLAGS`, so a future final-gate check that needs another flag must add it
  to the same value.

## Next-phase notes

### Task 3

- `go run ./cmd/good-vibes config show` prints the new pin at `[implement.final.verify.env]`, and
  `go run ./cmd/good-vibes docs lint` passes.
- The final gate's env is the saved profile (which already holds `[implement.verify] env`) plus the final pins, as
  `lane.verifyCommands` applies them; `checks_test.go` proves the ordering. Keep that wording if the docs are edited
  again.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `good-vibes.toml`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: docs 200ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
