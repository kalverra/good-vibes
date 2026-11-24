# Phase 1: Phase 1: Add the run policy and save the verify budget

## Done

### Task 1: Add `Policy`, `PolicyFor`, `FinalMaxVerifyFails`, and `PhaseCadence` in `orchestrate` with table tests that pin today's `applyRunSettings` and `landMode` rules. Add `VerifyMaxFails` to `RunSettings`, fill it in `settingsFromConfig`, and have the task, phase-review, integration, and `lane.maxVerifyFails` budgets read it through the policy, with a resume test that keeps the saved budget after a config edit. Add the "Run policy" term to `GLOSSARY.md`.

- Added `Policy`, `PolicyFor`, `FinalMaxVerifyFails`, and `PhaseCadence` in `internal/orchestrate/policy.go`, with table
  tests that pin the saved-settings fallbacks and land precedence.
- Added `RunSettings.VerifyMaxFails` and filled it in `settingsFromConfig`, so a new run saves
  `implement.verify.max_fails`.
- The task, phase-review, integration, and `lane.maxVerifyFails` budgets now read `PolicyFor(...).MaxVerifyFails`.
- Added a resume test that keeps a saved `max_fails = 1` after the config is edited to 5.
- Added the "Run policy" term to `GLOSSARY.md`.

### Task 2: Make `runview` build the policy once and read round budget, final round budget, verify budget, cadence, and final gate presence from it, deleting `maxRoundsFor`, `finalMaxRoundsFor`, and `cadenceFor`. Make the feed read `Position.MaxVerifyFails`. Add the runview and feed tests for an edited config and the empty saved final verify. Update `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` to say a resume keeps `implement.verify.max_fails`.

- `runview` builds `orchestrate.PolicyFor` once in `LoadAt` and passes it to the position, lane, cadence, and final gate
  helpers, so the round, final round, and verify budgets and the gate presence all come from one policy.
- Deleted `maxRoundsFor`, `finalMaxRoundsFor`, and `cadenceFor`; the final gate now tests `Policy.FinalVerify.Empty()`.
- The feed reads `Position.MaxVerifyFails` instead of re-reading `implement.verify.max_fails`.
- Added runview and feed tests for a saved budget surviving a config edit, a pre-field run reading config, and an empty
  saved final verify turning the gate off despite config checks.
- Documented in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` that a resume keeps
  `implement.verify.max_fails`.

## Deviations

### Task 1

None. The design sequences the runner snapshot and the remaining loop reads into phase 2, so the budgets call
`PolicyFor` through `lane.policy()` for now.

## Open issues

### Task 1

The final gate still reads `implement.final.verify.max_fails` from config, not `Policy.FinalMaxVerifyFails`. Phase 2
must move it. `runview` and the feed still read `implement.verify.max_fails` directly.

### Task 2

The loop still calls `PolicyFor` through `lane.policy()` per use, and the final gate still reads
`implement.final.verify.max_fails` from config instead of `Policy.FinalMaxVerifyFails`. `applyRunSettings` still mutates
`opts.Config`. Phase 2 must move the snapshot onto `runner` and remove those reads.

## Next-phase notes

### Task 1

- Phase 2 should replace `lane.policy()` with the runner's saved policy snapshot, moved onto `runner` in `Run`.
- `applyRunSettings` still mutates `opts.Config`; do not read policy-owned fields from config in the loop.
- The runview and feed tasks still need to switch to the policy and `Position.MaxVerifyFails`.

### Task 2

- Build the policy on `runner` in `Run` after `PlanResume` sets the team count, then replace `lane.policy()` with the
  snapshot.
- Move the final gate's verify config and budget to `Policy.FinalVerify` and `Policy.FinalMaxVerifyFails`, then delete
  `applyRunSettings` and its config reads.
- `savedRoster` exists only to pass a nil-safe roster into `PhaseCadence`; keep views off `cfg` for policy-owned fields.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/policy.go`
- `internal/orchestrate/policy_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 8.7s, test 1m11s, docs 1.3s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
