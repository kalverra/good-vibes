# Phase 1: Phase 1: Ship recipe and its pre-checks

## Done

### Task 1: Replace `implement.final.land` with `implement.final.ship`: validate the step order, read a saved `land` as a recipe, and run the steps in order in `cli.ship` through `landSession`, opening the landing screen at a blocking step and printing the finishing command without a terminal. Update `docs/reference/config.md` and the landing section of `docs/concepts/orchestrated-runs.md`, add **Ship recipe** to `GLOSSARY.md`, and amend the Overview diagram in `ARCHITECTURE.md` so land and publish read as one ship step.

- Replaced `implement.final.land` with `implement.final.ship`, an ordered recipe validated in config: `ask` alone,
  `sign` first, `push` after `merge`, and at most one of `merge`, `checkout`, or `pr`. The old `land` config key is
  rejected with a message naming `final.ship`.
- Saved runs keep the recipe in `RunSettings.Ship`. A run saved with only `land` maps to a one-step recipe, and `none`
  maps to an empty one.
- `cli.ship` replaces `cli.applyLand`. It replays the branch, runs recipe steps through `landSession`, opens the landing
  screen at the first blocking step with that action preselected, and without a terminal stops, keeps the branch, and
  prints the commands that finish the recipe.
- `--print` now shows `ship <steps>`, and the landing screen accepts a preselected action.
- Updated `docs/reference/config.md`, the shipping section of `docs/concepts/orchestrated-runs.md`,
  `docs/reference/commands.md`, **Ship recipe** in `GLOSSARY.md`, and the Overview diagram in `ARCHITECTURE.md`.

### Task 2: Add `BuiltinCheck` to `implement.PreCheckOptions` and the recipe checks: the signing probe, provider readiness with remote and base, and the base branch and upstream for `merge` and `push`. Document them in the readiness checks section of `docs/concepts/orchestrated-runs.md`.

- Added `implement.BuiltinCheck` and `PreCheckOptions.Builtin`; built-ins run after the configured checks and report in
  the same failure list.
- Added recipe checks in `internal/orchestrate/recipecheck.go`: a signing probe, provider/remote/base readiness for `pr`,
  the base branch for `merge`, and the base upstream for `push`. A resume reads the recipe the saved run carries.
- Added `gitx.Repo.SignProbe`, which signs a dangling commit on the empty tree, and `gitx.Repo.UpstreamOf`.
- `orchestrate.Options` now takes a `publish.Provider`, supplied by the CLI through `resolvePublishProvider`.
- Documented the checks in the readiness section of `docs/concepts/orchestrated-runs.md` and raised that doc's line
  budget.

## Deviations

### Task 1

- Kept a read-only `land` field on `RunSettings` instead of a custom JSON unmarshaller. `ShipRecipe` maps it to a
  recipe, so old state files keep their behavior while new runs write only `ship`.
- The `merge` step still uses `MergeBranch`, which fast-forwards and otherwise merges. A strict fast-forward belongs
  with the base sync and resync work in later phases.
- A `push` failure prints the finishing command instead of opening the screen, because the screen has no push action.
  A failed `sign`, `pr`, or blocking `merge`/`checkout` does open the screen.

### Task 2

- The signing probe uses a 30-second timeout instead of the 10-second pre-check default, so a person has time to answer
  a pinentry prompt. The design asked for a timeout but named no value.
- `orchestrate` does not build a provider. The CLI resolves it and passes it in, so a nil provider fails a `pr` recipe
  with an error that names `publish.provider`.
- `TestRunSavesSettings` and `TestRunResumeUsesSavedSettings` now use a `merge` recipe instead of `sign, merge`. Their
  temp repos have no signing key, and the point of those tests is saved settings, not the probe.

## Open issues

### Task 1

- Phase 4 must move `printRunReport` after `ship` and call `orchestrate.Resync` before the first step.
- After the sync work lands, the `merge` step should be a fast-forward, and the report needs the ship section.
- If a blocking step is finished with a different screen action, `ship` stops and prints the remaining commands rather
  than guessing how to continue.

### Task 2

- The `merge` check confirms the base branch exists but not that the main worktree has it checked out. If a person
  leaves another branch checked out, `MergeBranch` still merges into that branch.
- A resume with a saved `sign` recipe probes signing again even when the run already materialized signed commits. That
  is harmless but can prompt a second time.

## Next-phase notes

### Task 1

- Read the resolved recipe from `orchestrate.PolicyFor(run, cfg).Ship`; it already maps legacy saved modes and defaults
  a nil config to `["ask"]`.
- Recipe step names are `config.ShipAsk`, `ShipSign`, `ShipMerge`, `ShipCheckout`, `ShipPush`, and `ShipPR`.
- `applyLandInteractive` still serves `commit --merge|--checkout` directly and is not recipe-aware; leave it for the
  manual commit path.
- Pre-check work can switch on the resolved recipe: `sign` for a `sign` step or `implement.commit = "sign"`, `pr` for a
  `pr` step, and base/upstream checks for `merge` and `push`.

### Task 2

- Extend recipe checks in `internal/orchestrate/recipecheck.go`; `implement.BuiltinCheck` is generic.
- The provider is already on `orchestrate.Options`, so the ship-time resync and report work can build on it without
  another CLI plumbing change.
- `savedRecipeRun` loads the resumable run before the claim only to choose checks. The claim still owns validation and
  any mutation.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/analyze/finding_test.go`
- `internal/cli/export_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/names_internal_test.go`
- `internal/gitx/remote.go`
- `internal/gitx/sign.go`
- `internal/gitx/sign_test.go`
- `internal/implement/precheck.go`
- `internal/implement/precheck_test.go`
- `internal/orchestrate/policy.go`
- `internal/orchestrate/policy_test.go`
- `internal/orchestrate/recipecheck.go`
- `internal/orchestrate/recipecheck_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/startplan_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/tui/land.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 8.3s, test 1m14.8s, docs 1.5s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
