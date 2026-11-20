# Phase 2: Phase 2: Compose complexity and risk in start planning and CLI implement

## Done

### Task 3: Add `Ratings` to `implement.Brief`, compose `implement.complexity` and `implement.risk` directly in `orchestrate.PlanStart` (`by rating` choice, per-phase worker/reviewers/cadence, max-complexity `MaxRounds`, and max-risk `FinalConfig` overlay), simplify `RunProfile`, and cover precedence and `Draft` replanning in `internal/orchestrate` tests.

- Added `Ratings change.Ratings` to `implement.Brief`, populated via `change.EffectiveRatings(todo, proposal.Meta)` in `inspect`.
- Added `ExplicitMaxRounds` to `orchestrate.StartInput` and simplified `orchestrate.RunProfile` to `--profile` then `implement.profile` (removing `effortProfile` and `mappedProfile`).
- Replaced `buildEffortRoster` with `buildRatingRoster` in `orchestrate.PlanStart` to emit a `"by rating"` `StartChoice` composing per-phase `implement.complexity` worker and `implement.risk` reviewers/cadence (with bare-tier reviewers inheriting the phase's resolved worker harness and `reviewers = []` clearing reviewers), max-complexity `MaxRounds` (unless `ExplicitMaxRounds`), and max-risk `FinalConfig` overlay.
- Updated `internal/cli/implement.go` (`withRunProfile`), `internal/cli/implement_internal_test.go`, `internal/cli/implement_test.go`, and `internal/cli/start_plan_characterization_test.go` for the simplified `RunProfile` and rating-based `PlanStart`.
- Updated `internal/orchestrate/startplan_test.go` and `internal/orchestrate/draft_test.go` to cover rating composition, precedence (`--profile`, `ExplicitMaxRounds`, omitted vs empty reviewers), error cases, and `Draft` replanning with overlaid `FinalConfig`.

### Task 4: Wire `internal/cli/implement.go` to the rating-based `PlanStart` (passing explicit `--max-rounds` flag state, dropping `changeEffort`/`effortProfiles`, and printing complexity/risk in `--print` and `--resume --print`) with CLI characterization and implement tests.

- Wired `ExplicitMaxRounds: flags.maxRoundsSet` and dropped `effortProfiles` from `chooseStart` and `printRunPlan` in `internal/cli/implement.go`, skipping profile loading when `--no-pick` or `--print` runs without a screen.
- Updated `--print` and `--resume --print` in `internal/cli/implement.go` to print `complexity <level>, risk <level>` (omitting empty axes) and `[c:<badge> r:<badge>]` per-phase roster badges via `writeRatingRoster`, keeping `writeSavedRoster` for `internal/cli/change_cmds.go` until Phase 3 and removing the unused `todoEfforts` helper.
- Updated `selectInitialChoice` in `internal/orchestrate/startplan.go` so an explicit `--profile` without preloaded `Profiles` selects the `"orchestrated"` choice rather than `"by rating"`.
- Updated `internal/cli/start_plan_characterization_test.go` and `internal/cli/implement_test.go` for complexity/risk `--print`, `--resume --print`, and `--max-rounds` precedence over `implement.complexity.<level>.max_rounds`.

## Deviations

### Task 3

- Updated `withRunProfile` in `internal/cli/implement.go` (removing `changeEffort` and passing `(flags.profile, loaded.Config)`) and updated the legacy `implement.effort` / `by effort` tests in `internal/cli` (`implement_internal_test.go`, `implement_test.go`, `start_plan_characterization_test.go`) ahead of Task 4 so `go test ./...` passes after simplifying `RunProfile` and switching `PlanStart` to `by rating`.

### Task 4

- Extracted `selectInitialChoice` in `internal/orchestrate/startplan.go` and skipped `"by rating"` when `in.ExplicitProfile` is true and `Profiles` is nil, because `--print` and `--no-pick` no longer preload `Profiles` and otherwise fell back to `"by rating"` instead of the `--profile` config.
- Kept `writeSavedRoster` in `internal/cli/implement.go` alongside `writeRatingRoster` because `internal/cli/change_cmds.go` still passes `viewEfforts(view)` until Phase 3 updates `internal/runview` and `status`.

## Open issues

### Task 4

- `internal/cli/change_cmds.go` (`status` / `status <slug>`) and `writeSavedRoster` still use `runview.View.Effort` until Phase 3 migrates `internal/runview`.

## Next-phase notes

### Task 3

- Task 4 should wire `ExplicitMaxRounds` in `internal/cli/implement.go`, update `--print` / `--resume --print` output for `complexity`/`risk` (including `max rounds` from `def.Roles.MaxRounds` and `complexity`/`risk` badges), and drop any remaining `effort` helper/profile-loading paths in `internal/cli/implement.go`.

### Task 4

- Phase 3 (`internal/runview`, `internal/feed`, `internal/cli/change_cmds.go`, `internal/watch`, `internal/tui`, `internal/herdr`) can remove `writeSavedRoster` and `viewEfforts` once `status <slug>` switches to `Ratings` and `writeRatingRoster`.

## Files touched

- `internal/cli/change_cmds.go`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/implement/implement.go`
- `internal/implement/implement_test.go`
- `internal/orchestrate/draft_test.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/startplan_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint reused, test 1m9.5s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 1
