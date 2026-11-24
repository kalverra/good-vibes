# Phase 2: Phase 2: Replace the config copy with the policy everywhere

## Done

### Task 3: Store the policy on the runner and move every loop read of reviewer session, review context, prompts, cadence, final verify, and teams to it, including `loadReviewPrompts`, `reviewContextError`, the final gate, and `FinalFallback`. Make `PlanResume` read teams and final verify from the policy. Delete `applyRunSettings`, with a resume test that a saved prompt override survives a config change.

- `Start` builds `PolicyFor(run, opts.Config)` once, after the resume plan writes the team count, and stores it on
  `runner`. Lanes read the snapshot for the verify budget, cadence, reviewer session, teams, and final gate checks.
- `loadReviewPrompts` and `reviewContextError` take the policy's prompts and review context; the final gate and the final
  worker prompt read `Policy.FinalVerify`, and the gate budget reads `Policy.FinalMaxVerifyFails`.
- `PlanResume` reads teams, final verify, and the run-wide cadence from `PolicyFor`; `FinalFallback` and `PlanFinal` take
  the cadence as an argument instead of re-reading config.
- Deleted `applyRunSettings`, so `opts.Config` is no longer mutated at start or resume.
- Added `TestRunResumeKeepsSavedPromptOverrides`, which resumes after a config prompt change and asserts the reviewer
  prompt still comes from the saved override.

### Task 4: Make `cli` read the land mode and the `status` final verify fallback from the policy, deleting `landMode`.

- `applyLand` reads the landing choice from `orchestrate.PolicyFor(run, cfg).Land`, and the resume and new-run print
  plans in `internal/cli/implement.go` do the same. Deleted `landMode` from `internal/cli/land.go`.
- `printStatus` takes its final verify fallback from `orchestrate.PolicyFor(run, cfg).FinalVerify` instead of reading
  `run.Settings.FinalVerify` and then config by hand.
- Added `TestApplyLandUsesSavedLandOverConfig`, which lands a run saved with checkout against a config that says merge
  and asserts the branch is checked out.

### Task 5: Docs: update the run-record and resume passages in `docs/concepts/orchestrated-runs.md` so they name the run policy as the one place saved settings meet config.

- The resume passage in `docs/concepts/orchestrated-runs.md` now names the run policy as the one place saved settings
  meet config, and says the loop, the resume plan, and every view read it.
- The saved verify-budget passage says the policy reads the budget back over config, so a resume and every view keep it
  after a config edit.
- The saved team-count passage says the policy reads the count back over config, so a resume keeps it when config
  changes.
- The doc stays inside its 1240-line budget and `good-vibes docs lint` passes.

## Deviations

### Task 3

- The design named only `FinalFallback` for the cadence argument. `PlanFinal` also takes it, because `PlanResume` must
  hand the saved cadence to the final fallback and a local config copy would hide the source.
- `resumeRoles` now sets the cadence from the policy on a lineup resolved from config, so a saved cadence is not
  replaced when the saved roles have no harness. Agent selection is unchanged.

### Task 4

None. The policy supplies the land mode, and `PlanResume` already returns `policy.FinalVerify`, so the status fallback
only covers a plan that cannot be built.

## Open issues

### Task 3

- `cli` still reads the land mode and the `status` final verify from config. The next task moves both to the policy.
- `PlanResume` still passes final reviewers, worker, and round rules from config; only the final verify check and cadence
  come from the policy, as the design describes.
- A run saved with a team count but no reviewer session is treated as a pre-settings run, so `PolicyFor` ignores the
  saved count. `settingsFromConfig` always writes a reviewer session, so this only affects hand-built test records.

### Task 4

- `runview` and the feed still read `implement.verify.max_fails` and `implement.final.verify` from config. The later
  task moves both onto the policy.

### Task 5

`docs/reference/config.md` still says a resume keeps the saved `implement.verify.max_fails` without naming the run
policy. This task was scoped to `docs/concepts/orchestrated-runs.md`.

## Next-phase notes

### Task 3

- `landMode` should return `PolicyFor(run, cfg).Land` and the `status` final plan should read `Policy.FinalVerify`.
- The docs task should name the run policy as the one place saved settings meet config in the run-record and resume
  passages of `docs/concepts/orchestrated-runs.md`.
- Views must keep building their own policy from `run` and config; the loop's snapshot is not exposed to them.

### Task 4

- Build one policy in the runview build step and pass it to `positionOf`, `buildLanes`, `cadenceFor`, `maxRoundsFor`,
  `finalMaxRoundsFor`, and `finalGateOf`; `finalGateOf` should test `policy.FinalVerify.Empty()` so the view agrees with
  the loop.
- The feed should read `view.Position.MaxVerifyFails` rather than `cfg.Implement.Verify.MaxFails`.
- The docs task should name the run policy as the one place saved settings meet config in the run-record and resume
  passages of `docs/concepts/orchestrated-runs.md`.

### Task 5

- This was the last task in the change; no code changed, so the existing checks stand.
- The close-out can describe the run policy as the one seam where saved settings meet config, with the loop, resume
  plan, views, feed, and CLI all reading it.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/cli/change_cmds.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/resume.go`
- `internal/orchestrate/resume_test.go`
- `internal/orchestrate/retire_internal_test.go`
- `internal/orchestrate/roster.go`
- `internal/orchestrate/roster_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/wall_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: docs 1.1s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
