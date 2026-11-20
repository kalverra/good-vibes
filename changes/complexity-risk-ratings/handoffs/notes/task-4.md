## Done

- Wired `ExplicitMaxRounds: flags.maxRoundsSet` and dropped `effortProfiles` from `chooseStart` and `printRunPlan` in `internal/cli/implement.go`, skipping profile loading when `--no-pick` or `--print` runs without a screen.
- Updated `--print` and `--resume --print` in `internal/cli/implement.go` to print `complexity <level>, risk <level>` (omitting empty axes) and `[c:<badge> r:<badge>]` per-phase roster badges via `writeRatingRoster`, keeping `writeSavedRoster` for `internal/cli/change_cmds.go` until Phase 3 and removing the unused `todoEfforts` helper.
- Updated `selectInitialChoice` in `internal/orchestrate/startplan.go` so an explicit `--profile` without preloaded `Profiles` selects the `"orchestrated"` choice rather than `"by rating"`.
- Updated `internal/cli/start_plan_characterization_test.go` and `internal/cli/implement_test.go` for complexity/risk `--print`, `--resume --print`, and `--max-rounds` precedence over `implement.complexity.<level>.max_rounds`.

## Deviations

- Extracted `selectInitialChoice` in `internal/orchestrate/startplan.go` and skipped `"by rating"` when `in.ExplicitProfile` is true and `Profiles` is nil, because `--print` and `--no-pick` no longer preload `Profiles` and otherwise fell back to `"by rating"` instead of the `--profile` config.
- Kept `writeSavedRoster` in `internal/cli/implement.go` alongside `writeRatingRoster` because `internal/cli/change_cmds.go` still passes `viewEfforts(view)` until Phase 3 updates `internal/runview` and `status`.

## Open issues

- `internal/cli/change_cmds.go` (`status` / `status <slug>`) and `writeSavedRoster` still use `runview.View.Effort` until Phase 3 migrates `internal/runview`.

## Next-phase notes

- Phase 3 (`internal/runview`, `internal/feed`, `internal/cli/change_cmds.go`, `internal/watch`, `internal/tui`, `internal/herdr`) can remove `writeSavedRoster` and `viewEfforts` once `status <slug>` switches to `Ratings` and `writeRatingRoster`.

## Commit

Wire CLI implement to rating-based start planning

Pass explicit max-rounds state, drop legacy effort profile loading, and render complexity and risk ratings in `--print` and `--resume --print` so the CLI reflects the orthogonal rating plan.
