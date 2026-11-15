# Phase 2: Phase 2: Remove the anonymous fix configuration

## Done

### Task 4: Remove gate-level `Fix` and its gate/log paths, update all orchestration and prompt callers to the one check list, add actionable old-key migration errors for task/final/profile configs, convert this repo's own lint check, and update config, prompt, and run tests.

- Removed `VerifyConfig.Fix`; `Empty`, `Clone`, and the gate now derive only from `Checks`, and the embedded defaults example shows `lint` as a `fix = true` check.
- Removed `Result.Fixed`, `Result.FixLog`, `runFixStep`, `runFixes`, `fixResultKey`, the `## Fix` log section, and the `fix changed` summary suffix. `gate.Run` snapshots only the tree the fixing checks leave, which remains the base for the unmarked-writer warning.
- `merge` now rejects a gate-level `fix` key with an origin and a concrete migration: move each command into the sibling `[[<gate>.checks]]` list with a unique `name`, its `run`, and `fix = true`. This covers `implement.verify`, `implement.final.verify`, and `implement.profiles.<name>.final.verify`; the older bare `verify = [...]` message now points at named checks and `fix = true` instead of a fix list.
- Worker, phase-fix, integration, and final prompts take one check list. A fixing check reads `- name: ... (fixing)` and the prompt says fixing checks run first, one at a time in config order, and may rewrite files.
- Converted this repo's own `lint` check to `run = "golangci-lint run ./... --fix"` with `fix = true`, and updated config, prompt, and run tests.

### Task 5: Docs: update the config and command references, orchestrated-run concepts, init config template and golden, redefine **Gate** and add **Fixing check** in `GLOSSARY.md`, document that `paths` cover rewrites, and run docs lint.

- Rewrote the `implement.verify` gate section in `docs/reference/config.md`: one ordered named-check list, fixing checks first and serial, gating on exit status, evolving changed-file applicability, named rewrite reporting, and post-run reuse. Removed the `implement.verify.fix` key row and documented the gate-level `fix` migration for task, final, and profile-final configs.
- Documented the `paths` contract that a fixing check's patterns cover every file it reads and writes, with the stale-output cost spelled out, and noted that the final gate keeps no store and runs fresh.
- Updated `docs/reference/commands.md` so `verify` explains config-order selection, named rewrite output, and reuse of a fixing check's post-run pass.
- Updated `docs/concepts/orchestrated-runs.md`: the loop, check rows, reuse, review cadence, run environment, worker and reviewer prompts, verify safety, final verify shape, and verify log all describe the one check list.
- Added a verify block with a `fix = true` lint check to `internal/templates/files/config.toml`, refreshed its golden, redefined **Gate** and added **Fixing check** in `GLOSSARY.md`. `good-vibes docs lint` and `good-vibes check fixing-checks` pass.

## Deviations

### Task 4

- The design said to make the init template use the new shape and update its golden. The init template has no verify block and never did, so there was nothing to convert. I updated the embedded defaults example instead and corrected the design line.

### Task 5

- Task 4 said the init template had no verify block and left its golden unchanged. This task explicitly names the template and golden, so I added the block and refreshed the golden, and corrected the design's living-docs sentence to match.

## Open issues

### Task 4

- Docs are still Phase 2's docs task: the config and command references still describe a gate-level `fix` list, and `GLOSSARY.md` still defines **Gate** with fix commands first. The glossary needs **Fixing check** too.
- The installed `good-vibes` on PATH was older than the new `fix = true` check field, so it could not decode this repo's own config and the docs check failed. It was refreshed from this worktree (`GOBIN=... go install ./cmd/good-vibes`), and `good-vibes docs lint` now passes. The install is an environment fix, not a repo change; anyone building this branch should install the new binary before running the gate.
- The long-running `good-vibes implement` process keeps the verify config it loaded at run start, so changes to this repo's `good-vibes.toml` do not affect the current run's gate commands. This task's conversion takes effect after the run.
- The config reference still needs the contract that a fixing check's `paths` cover every file it reads and writes.

### Task 5

- None.

## Next-phase notes

### Task 4

- The docs task owns `docs/reference/config.md`, `docs/reference/commands.md`, `docs/concepts/orchestrated-runs.md`, and `GLOSSARY.md`. The migration text is in `internal/config/config.go`'s `merge`; mirror it in the reference.
- The init template (`internal/templates/files/config.toml`) still has no verify block. If the docs task wants new projects to start with a fixing check, it must add one to the template and its golden.

### Task 5

- This is the last task in the design. Every phase checkbox is done after the binary ticks this one; the change is ready for close-out.
- The init template now gives new projects a fixing `lint` check and a reading `test` check. It does not pin a toolchain, so a new project whose `paths` or commands differ still needs an edit.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `good-vibes.toml`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gate/gate.go`
- `internal/gate/gate_test.go`
- `internal/gate/inputs.go`
- `internal/orchestrate/checks_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/review_test.go`
- `internal/templates/files/config.toml`
- `internal/templates/testdata/golden/config.toml`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: test 59s, docs 1s; skipped: lint (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 2
