# Phase 1 handoff

## Done

- Added `Env []string` and `Exec ExecFunc` to `gate.Options`. A `commandRunner` now holds the gate's context, dir, env,
  and exec, and every fix and check command goes through it. `runShell` takes a full environment; a nil env still
  inherits the binary's, so existing callers keep working. A nil `Exec` falls back to `sh -c`, which leaves the single
  execution seam `shared-check-slots` needs.
- Added `internal/orchestrate/env.go`: `buildEnvProfile` pins the binary's `PATH`, then `TMPDIR`, `TMP`, `TEMP`, and
  `GOTMPDIR` at `<worktree>/.good-vibes/tmp`, then `[implement.verify] env`; `mapEnv` renders pins sorted so a rebuild
  is stable; `applyEnv` replaces keys in place and drops malformed entries. `lane.ensureEnv` builds the profile once per
  lane, saves it, and creates the temp folder; a saved profile wins so a resume keeps the same values. `lane.commandEnv`
  layers the calling process's environment, the saved profile, and any per-gate pins.
- Saved the profile as `Run.EnvProfile` and `LaneState.EnvProfile` with `omitempty`. A state file from before the field
  loads with an empty profile and builds one on the next start.
- Built the run lane's profile in `setup` (through the new `prepareWorktree`) and each group lane's in `prepareLanes`.
  `verifyCommands` now takes per-gate `pins` and passes `l.commandEnv(pins)` as `gate.Options.Env`. Task, phase, and
  integration gates reach it through `runVerify` with no pins; the final gate passes `commands.Env`, so
  `[implement.final.verify] env` applies over the saved profile.
- Added `VerifyConfig.Env map[string]string`, cloned it in `VerifyConfig.Clone`, and validated variable names (non-empty,
  no `=`, no NUL). `defaults.toml` documents the table with a `GOFLAGS` example.
- Tests: `gate` proves every fix and check sees the caller env and that one `Exec` receives all three commands with the
  same dir and env. `orchestrate` runs a real run with a fix, a check, and a final gate and asserts all four temp
  variables, `PATH`, and the pinned value; it also checks the saved profile and that `git status` ignores the temp
  folder. `state` loads a hand-written `state.json` without `env_profile`. `config` parses `verify.env` and
  `final.verify.env`, including inside a profile.
- Docs: the run environment section in `docs/concepts/orchestrated-runs.md`, and `implement.verify.env` plus its
  inheritance rules in `docs/reference/config.md`.

## Deviations

- The design reads as if `[implement.verify] env` is applied after the saved profile. The implementation bakes those
  pins into the profile when it is first built, so they are persisted in `state.json` with `PATH` and the temp
  variables. Per-gate pins (`final.verify.env`) are still applied over the profile at command time. This follows the
  task text ("binary `PATH`, temp variables ..., then `[implement.verify] env`") and keeps resume behavior identical to
  the values the first gate ran with.
- `gate.Options.Store` from the design's sketch is not present. It belongs to Phase 2 and no phase-1 behavior needs it.

## Open issues

- Because `[implement.verify] env` is part of the saved profile, editing that table mid-run does not change a resumed
  run's environment. A fresh run picks the new value up. Phase 2 should compute the result key from the env the gate
  actually runs with (saved profile plus gate pins), not straight from `config.VerifyConfig.Env`, or a config edit
  could move the key while the command env stays fixed.
- A final gate inherits the `[implement.verify] env` pins baked into the profile and adds `[implement.final.verify] env`
  on top. There is no way to unpin an inherited variable for the final gate; a project that needs that would have to
  set the same key to an empty value. The test asserts the additive behavior.
- `ensureEnv` is fatal during `setup` and `prepareLanes` but only logs a warning inside `verifyCommands`, which then
  keeps the lane's existing profile. A failed profile build (for example, an unwritable worktree) therefore surfaces as
  a command error rather than a gate setup error, which matches the "sandbox refuses the temp folder" risk.
- `lane.commandEnv` reads `os.Environ()` on every gate, so two gates in one run see different inherited variables if
  the process environment changed. Only the pinned keys are stable. The design accepted this: the key must not depend
  on inherited values.

## Next-phase notes

- The reuse seam is already in place: `gate.Options` has `Env` and `Exec`, and `verifyCommands` is the only caller.
  Add `Store` beside them rather than adding a new call site.
- `verifyCommands(ctx, cfg, logName, changed, into, pins)` already takes the per-gate pins and builds the command env.
  A store lookup keyed on that env belongs in the same path.
- `lane.commandEnv` is the one place a gate's full environment is assembled. Key the digest on the same values so a
  command that runs and a key that was recorded can never disagree.
- `newRunProject`, `startRun`, and `fakeHarness` in `internal/orchestrate/checks_test.go` make end-to-end gate tests
  cheap; `TestRunCommandsSeeEnvProfile` shows the pattern, including reading the saved run back through
  `orchestrate.NewStore`.
- `.good-vibes/tmp` inherits the `.good-vibes/` ignore rule, so the temp folder never reaches a checkpoint. Keep that
  true if Phase 2 writes store files under `.good-vibes/runs/<id>/checks/`.
- The fix step now runs with the run env. Phase 2's fix-skip rule must not change how the env is built, or a skipped
  fix and a fresh fix would run under different environments.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gate/gate.go`
- `internal/gate/gate_test.go`
- `internal/orchestrate/checks_test.go`
- `internal/orchestrate/env.go`
- `internal/orchestrate/env_internal_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/progress.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 1.4s, test 30.9s, docs 0s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
