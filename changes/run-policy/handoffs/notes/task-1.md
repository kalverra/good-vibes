# Task 1 notes

## Done

- Added `Policy`, `PolicyFor`, `FinalMaxVerifyFails`, and `PhaseCadence` in `internal/orchestrate/policy.go`, with table
  tests that pin the saved-settings fallbacks and land precedence.
- Added `RunSettings.VerifyMaxFails` and filled it in `settingsFromConfig`, so a new run saves
  `implement.verify.max_fails`.
- The task, phase-review, integration, and `lane.maxVerifyFails` budgets now read `PolicyFor(...).MaxVerifyFails`.
- Added a resume test that keeps a saved `max_fails = 1` after the config is edited to 5.
- Added the "Run policy" term to `GLOSSARY.md`.

## Deviations

None. The design sequences the runner snapshot and the remaining loop reads into phase 2, so the budgets call
`PolicyFor` through `lane.policy()` for now.

## Open issues

The final gate still reads `implement.final.verify.max_fails` from config, not `Policy.FinalMaxVerifyFails`. Phase 2
must move it. `runview` and the feed still read `implement.verify.max_fails` directly.

## Next-phase notes

- Phase 2 should replace `lane.policy()` with the runner's saved policy snapshot, moved onto `runner` in `Run`.
- `applyRunSettings` still mutates `opts.Config`; do not read policy-owned fields from config in the loop.
- The runview and feed tasks still need to switch to the policy and `Position.MaxVerifyFails`.

## Commit

Add run policy and save the verify budget

A resumed run was reading the current config's verify budget instead of the one it saved, and the loop and views
re-derived the same fallbacks independently. One pure policy now owns those rules and the loop's verify budgets read it.
