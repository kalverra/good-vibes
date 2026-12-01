# Task 3: One prepared start

## Done

- Added `implement.Brief.Todo()` so the brief hands back the TODO it already parsed, and asserted it in
  `TestInspectReturnsNextPhase`.
- Added `orchestrate.StartFlags`, `StartRequest`, `PreparedStart`, and `PrepareStart`, which reads the brief through
  `implement.Inspect` or `InspectResume`, drops the rating brief only when `SetsRoles` is set, plans through
  `PlanStart`, and returns warnings for the default pair at the brief's risk.
- Added `TestPrepareStart`, a table over a temp change store and `fakeMachine` that carries the characterization cases'
  choice matrix, default choice, roster, final gate, teams, and warnings.
- Covered the extra cases: a role override that keeps `Brief.Ratings` for the risk warning, `AllowDone` refusing a
  finished TODO and then planning it from phase 1, a plain config with nil profiles, a max-rounds flag that beats the
  complexity default, and a machine warning.
- Moved the ten `PlanStart` tests and their `ratingStartConfig` helper from `cli/implement_internal_test.go` into
  `orchestrate/startplan_test.go`.

## Deviations

None.

## Open issues

- `cli` still builds its two `StartInput`s by hand. Task 4 replaces both with `cli.prepareStart` and `PrepareStart`.
- `PrepareStart` requires a non-nil `Changes` store. The CLI caller can pass the `change.Store` it already builds for
  `implement.Inspect`, or `change.NewStore(cfg.ChangesDir(dir))` where only config is at hand.

## Next-phase notes

- `PreparedStart.Brief` stays full when `Flags.SetsRoles` is true; only `StartInput.Brief` is dropped. The screen and
  the warning risk must keep reading the full brief.
- `PreparedStart.Todo` is the brief's own TODO, so `--print` no longer needs `implement.Validate` to find groups, task
  counts, or the next task.
- `PreparedStart.Warnings` is already the list for `Plan.Default().Pair` at the brief's risk. `chooseStart` and
  `printRunPlan` should render it rather than calling `PairWarnings` again.
- `TestPrepareStart` now owns the per-choice matrix for every characterization case. Phase 4 can drop the matching
  assertions from `TestStartPlanCharacterization` case by case.

## Commit

Prepare a new run's start inputs in one place

The start screen and `--print` built the same plan inputs twice, and each copy decided the finished-TODO and role
override rules slightly differently. One prepared start gives both renderings the plan, the full brief, the TODO, and
the warnings from a single read of disk.
