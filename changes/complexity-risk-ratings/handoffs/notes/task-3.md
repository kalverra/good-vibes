# Task 3 Notes

## Done

- Added `Ratings change.Ratings` to `implement.Brief`, populated via `change.EffectiveRatings(todo, proposal.Meta)` in `inspect`.
- Added `ExplicitMaxRounds` to `orchestrate.StartInput` and simplified `orchestrate.RunProfile` to `--profile` then `implement.profile` (removing `effortProfile` and `mappedProfile`).
- Replaced `buildEffortRoster` with `buildRatingRoster` in `orchestrate.PlanStart` to emit a `"by rating"` `StartChoice` composing per-phase `implement.complexity` worker and `implement.risk` reviewers/cadence (with bare-tier reviewers inheriting the phase's resolved worker harness and `reviewers = []` clearing reviewers), max-complexity `MaxRounds` (unless `ExplicitMaxRounds`), and max-risk `FinalConfig` overlay.
- Updated `internal/cli/implement.go` (`withRunProfile`), `internal/cli/implement_internal_test.go`, `internal/cli/implement_test.go`, and `internal/cli/start_plan_characterization_test.go` for the simplified `RunProfile` and rating-based `PlanStart`.
- Updated `internal/orchestrate/startplan_test.go` and `internal/orchestrate/draft_test.go` to cover rating composition, precedence (`--profile`, `ExplicitMaxRounds`, omitted vs empty reviewers), error cases, and `Draft` replanning with overlaid `FinalConfig`.

## Deviations

- Updated `withRunProfile` in `internal/cli/implement.go` (removing `changeEffort` and passing `(flags.profile, loaded.Config)`) and updated the legacy `implement.effort` / `by effort` tests in `internal/cli` (`implement_internal_test.go`, `implement_test.go`, `start_plan_characterization_test.go`) ahead of Task 4 so `go test ./...` passes after simplifying `RunProfile` and switching `PlanStart` to `by rating`.

## Open issues

None.

## Next-phase notes

- Task 4 should wire `ExplicitMaxRounds` in `internal/cli/implement.go`, update `--print` / `--resume --print` output for `complexity`/`risk` (including `max rounds` from `def.Roles.MaxRounds` and `complexity`/`risk` badges), and drop any remaining `effort` helper/profile-loading paths in `internal/cli/implement.go`.

## Commit

Compose complexity and risk in orchestrate.PlanStart

Replace the effort-to-profile indirection in start planning with direct
orthogonal composition of implement.complexity and implement.risk. This
gives each phase independent worker and review settings while keeping
run-wide round budgets and final-gate overlays consistent across Draft
replanning.
