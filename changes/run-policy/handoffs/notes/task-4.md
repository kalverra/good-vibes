# Task 4 notes

## Done

- `applyLand` reads the landing choice from `orchestrate.PolicyFor(run, cfg).Land`, and the resume and new-run print
  plans in `internal/cli/implement.go` do the same. Deleted `landMode` from `internal/cli/land.go`.
- `printStatus` takes its final verify fallback from `orchestrate.PolicyFor(run, cfg).FinalVerify` instead of reading
  `run.Settings.FinalVerify` and then config by hand.
- Added `TestApplyLandUsesSavedLandOverConfig`, which lands a run saved with checkout against a config that says merge
  and asserts the branch is checked out.

## Deviations

None. The policy supplies the land mode, and `PlanResume` already returns `policy.FinalVerify`, so the status fallback
only covers a plan that cannot be built.

## Open issues

- `runview` and the feed still read `implement.verify.max_fails` and `implement.final.verify` from config. The later
  task moves both onto the policy.

## Next-phase notes

- Build one policy in the runview build step and pass it to `positionOf`, `buildLanes`, `cadenceFor`, `maxRoundsFor`,
  `finalMaxRoundsFor`, and `finalGateOf`; `finalGateOf` should test `policy.FinalVerify.Empty()` so the view agrees with
  the loop.
- The feed should read `view.Position.MaxVerifyFails` rather than `cfg.Implement.Verify.MaxFails`.
- The docs task should name the run policy as the one place saved settings meet config in the run-record and resume
  passages of `docs/concepts/orchestrated-runs.md`.

## Commit

Read CLI land and status verify from the policy

The CLI kept its own land-mode chain and a hand-written final verify fallback, so status could disagree with the loop
about a saved run's choices. Both now come from the same run policy the loop uses, and the duplicate helper is gone.
