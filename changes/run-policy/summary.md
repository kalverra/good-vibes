---
slug: run-policy
run: 20261124-224534-run-policy
outcome: done
generated: 2026-11-24T23:29:11Z
---

# Run summary: run-policy

## Outcome

- Status: done
- Branch: run-policy
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 39m35s
- Cost: $1.03
- Fresh input tokens: 572240
- Cache read tokens: 23930635
- Cache write tokens: 137631
- Output tokens: 142081

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1597632 | $0.56 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 23184955 | $0.47 |

## Phases

### Phase 1: Add the run policy and save the verify budget

Tasks:

- [x] Add `Policy`, `PolicyFor`, `FinalMaxVerifyFails`, and `PhaseCadence` in `orchestrate` with table tests that pin today's `applyRunSettings` and `landMode` rules. Add `VerifyMaxFails` to `RunSettings`, fill it in `settingsFromConfig`, and have the task, phase-review, integration, and `lane.maxVerifyFails` budgets read it through the policy, with a resume test that keeps the saved budget after a config edit. Add the "Run policy" term to `GLOSSARY.md`.
- [x] Make `runview` build the policy once and read round budget, final round budget, verify budget, cadence, and final gate presence from it, deleting `maxRoundsFor`, `finalMaxRoundsFor`, and `cadenceFor`. Make the feed read `Position.MaxVerifyFails`. Add the runview and feed tests for an edited config and the empty saved final verify. Update `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` to say a resume keeps `implement.verify.max_fails`.

Phase totals: 2 checkpoints, 11m20s, $0.16, 7303469 input / 47885 output / 7106936 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Replace the config copy with the policy everywhere

Tasks:

- [x] Store the policy on the runner and move every loop read of reviewer session, review context, prompts, cadence, final verify, and teams to it, including `loadReviewPrompts`, `reviewContextError`, the final gate, and `FinalFallback`. Make `PlanResume` read teams and final verify from the policy. Delete `applyRunSettings`, with a resume test that a saved prompt override survives a config change.
- [x] Make `cli` read the land mode and the `status` final verify fallback from the policy, deleting `landMode`.
- [x] Docs: update the run-record and resume passages in `docs/concepts/orchestrated-runs.md` so they name the run policy as the one place saved settings meet config.

Phase totals: 4 checkpoints, 26m36s, $0.84, 16327872 input / 81135 output / 15868493 cache read / 137631 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Docs checked

- docs/guides/herdr.md — still true: it describes the `verify n/m` pill and per-phase cadence; both still show, now from the saved budget and roster-then-run cadence, and no passage names a config source. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the resume, `status`, and land passages describe saved lineups and settings winning over config, which the policy now does for older runs too. (claude@claude-sonnet-5-5)
