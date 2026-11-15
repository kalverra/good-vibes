# Task 4: Remove the anonymous fix configuration

## Done

- Removed `VerifyConfig.Fix`; `Empty`, `Clone`, and the gate now derive only from `Checks`, and the embedded defaults example shows `lint` as a `fix = true` check.
- Removed `Result.Fixed`, `Result.FixLog`, `runFixStep`, `runFixes`, `fixResultKey`, the `## Fix` log section, and the `fix changed` summary suffix. `gate.Run` snapshots only the tree the fixing checks leave, which remains the base for the unmarked-writer warning.
- `merge` now rejects a gate-level `fix` key with an origin and a concrete migration: move each command into the sibling `[[<gate>.checks]]` list with a unique `name`, its `run`, and `fix = true`. This covers `implement.verify`, `implement.final.verify`, and `implement.profiles.<name>.final.verify`; the older bare `verify = [...]` message now points at named checks and `fix = true` instead of a fix list.
- Worker, phase-fix, integration, and final prompts take one check list. A fixing check reads `- name: ... (fixing)` and the prompt says fixing checks run first, one at a time in config order, and may rewrite files.
- Converted this repo's own `lint` check to `run = "golangci-lint run ./... --fix"` with `fix = true`, and updated config, prompt, and run tests.

## Deviations

- The design said to make the init template use the new shape and update its golden. The init template has no verify block and never did, so there was nothing to convert. I updated the embedded defaults example instead and corrected the design line.

## Open issues

- Docs are still Phase 2's docs task: the config and command references still describe a gate-level `fix` list, and `GLOSSARY.md` still defines **Gate** with fix commands first. The glossary needs **Fixing check** too.
- The installed `good-vibes` on PATH was older than the new `fix = true` check field, so it could not decode this repo's own config and the docs check failed. It was refreshed from this worktree (`GOBIN=... go install ./cmd/good-vibes`), and `good-vibes docs lint` now passes. The install is an environment fix, not a repo change; anyone building this branch should install the new binary before running the gate.
- The long-running `good-vibes implement` process keeps the verify config it loaded at run start, so changes to this repo's `good-vibes.toml` do not affect the current run's gate commands. This task's conversion takes effect after the run.
- The config reference still needs the contract that a fixing check's `paths` cover every file it reads and writes.

## Next-phase notes

- The docs task owns `docs/reference/config.md`, `docs/reference/commands.md`, `docs/concepts/orchestrated-runs.md`, and `GLOSSARY.md`. The migration text is in `internal/config/config.go`'s `merge`; mirror it in the reference.
- The init template (`internal/templates/files/config.toml`) still has no verify block. If the docs task wants new projects to start with a fixing check, it must add one to the template and its golden.
