# Task 3 notes

## Done

- `Start` builds `PolicyFor(run, opts.Config)` once, after the resume plan writes the team count, and stores it on
  `runner`. Lanes read the snapshot for the verify budget, cadence, reviewer session, teams, and final gate checks.
- `loadReviewPrompts` and `reviewContextError` take the policy's prompts and review context; the final gate and the final
  worker prompt read `Policy.FinalVerify`, and the gate budget reads `Policy.FinalMaxVerifyFails`.
- `PlanResume` reads teams, final verify, and the run-wide cadence from `PolicyFor`; `FinalFallback` and `PlanFinal` take
  the cadence as an argument instead of re-reading config.
- Deleted `applyRunSettings`, so `opts.Config` is no longer mutated at start or resume.
- Added `TestRunResumeKeepsSavedPromptOverrides`, which resumes after a config prompt change and asserts the reviewer
  prompt still comes from the saved override.

## Deviations

- The design named only `FinalFallback` for the cadence argument. `PlanFinal` also takes it, because `PlanResume` must
  hand the saved cadence to the final fallback and a local config copy would hide the source.
- `resumeRoles` now sets the cadence from the policy on a lineup resolved from config, so a saved cadence is not
  replaced when the saved roles have no harness. Agent selection is unchanged.

## Open issues

- `cli` still reads the land mode and the `status` final verify from config. The next task moves both to the policy.
- `PlanResume` still passes final reviewers, worker, and round rules from config; only the final verify check and cadence
  come from the policy, as the design describes.
- A run saved with a team count but no reviewer session is treated as a pre-settings run, so `PolicyFor` ignores the
  saved count. `settingsFromConfig` always writes a reviewer session, so this only affects hand-built test records.

## Next-phase notes

- `landMode` should return `PolicyFor(run, cfg).Land` and the `status` final plan should read `Policy.FinalVerify`.
- The docs task should name the run policy as the one place saved settings meet config in the run-record and resume
  passages of `docs/concepts/orchestrated-runs.md`.
- Views must keep building their own policy from `run` and config; the loop's snapshot is not exposed to them.

## Commit

Move every loop read onto the run policy

The loop read saved settings from a config copy that applyRunSettings mutated, so a resume could silently follow a config
edit and the copy hid which value came from the run. The runner now builds one policy before any lane starts, and every
loop read uses it.
