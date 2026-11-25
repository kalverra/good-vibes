# Task 2: recipe readiness checks

## Done

- Added `implement.BuiltinCheck` and `PreCheckOptions.Builtin`; built-ins run after the configured checks and report in
  the same failure list.
- Added recipe checks in `internal/orchestrate/recipecheck.go`: a signing probe, provider/remote/base readiness for `pr`,
  the base branch for `merge`, and the base upstream for `push`. A resume reads the recipe the saved run carries.
- Added `gitx.Repo.SignProbe`, which signs a dangling commit on the empty tree, and `gitx.Repo.UpstreamOf`.
- `orchestrate.Options` now takes a `publish.Provider`, supplied by the CLI through `resolvePublishProvider`.
- Documented the checks in the readiness section of `docs/concepts/orchestrated-runs.md` and raised that doc's line
  budget.

## Deviations

- The signing probe uses a 30-second timeout instead of the 10-second pre-check default, so a person has time to answer
  a pinentry prompt. The design asked for a timeout but named no value.
- `orchestrate` does not build a provider. The CLI resolves it and passes it in, so a nil provider fails a `pr` recipe
  with an error that names `publish.provider`.
- `TestRunSavesSettings` and `TestRunResumeUsesSavedSettings` now use a `merge` recipe instead of `sign, merge`. Their
  temp repos have no signing key, and the point of those tests is saved settings, not the probe.

## Open issues

- The `merge` check confirms the base branch exists but not that the main worktree has it checked out. If a person
  leaves another branch checked out, `MergeBranch` still merges into that branch.
- A resume with a saved `sign` recipe probes signing again even when the run already materialized signed commits. That
  is harmless but can prompt a second time.

## Next-phase notes

- Extend recipe checks in `internal/orchestrate/recipecheck.go`; `implement.BuiltinCheck` is generic.
- The provider is already on `orchestrate.Options`, so the ship-time resync and report work can build on it without
  another CLI plumbing change.
- `savedRecipeRun` loads the resumable run before the claim only to choose checks. The claim still owns validation and
  any mutation.

## Commit

Check ship recipe readiness before a run

A ship recipe that fails at the end wastes the whole run. These checks stop a start or resume before the claim, so a
missing signing key, forge login, remote, base branch, or upstream is fixed before any agent works.
