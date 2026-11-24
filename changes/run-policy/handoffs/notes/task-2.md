# Task 2 notes

## Done

- `runview` builds `orchestrate.PolicyFor` once in `LoadAt` and passes it to the position, lane, cadence, and final gate
  helpers, so the round, final round, and verify budgets and the gate presence all come from one policy.
- Deleted `maxRoundsFor`, `finalMaxRoundsFor`, and `cadenceFor`; the final gate now tests `Policy.FinalVerify.Empty()`.
- The feed reads `Position.MaxVerifyFails` instead of re-reading `implement.verify.max_fails`.
- Added runview and feed tests for a saved budget surviving a config edit, a pre-field run reading config, and an empty
  saved final verify turning the gate off despite config checks.
- Documented in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` that a resume keeps
  `implement.verify.max_fails`.

## Deviations

None.

## Open issues

The loop still calls `PolicyFor` through `lane.policy()` per use, and the final gate still reads
`implement.final.verify.max_fails` from config instead of `Policy.FinalMaxVerifyFails`. `applyRunSettings` still mutates
`opts.Config`. Phase 2 must move the snapshot onto `runner` and remove those reads.

## Next-phase notes

- Build the policy on `runner` in `Run` after `PlanResume` sets the team count, then replace `lane.policy()` with the
  snapshot.
- Move the final gate's verify config and budget to `Policy.FinalVerify` and `Policy.FinalMaxVerifyFails`, then delete
  `applyRunSettings` and its config reads.
- `savedRoster` exists only to pass a nil-safe roster into `PhaseCadence`; keep views off `cfg` for policy-owned fields.

## Commit

Read runview limits from the run policy

A view and the feed re-derived budgets and cadence from the current config, so they disagreed with a run after a config
edit and could show a final gate the loop would skip. The policy now owns those values for every reader.
