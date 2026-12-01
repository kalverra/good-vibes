# Phase 2: Phase 2: One prepared start

## Done

### Task 3: Add `implement.Brief.Todo()`, `orchestrate.StartFlags`, `StartRequest`, `PreparedStart`, and `PrepareStart`, with table tests over a temp change store and `fakeMachine` that cover each characterization case's choices, default, roster, final, teams, and warnings, plus the role-override, `AllowDone`, and nil-profiles cases. Move the ten `PlanStart` tests from `cli/implement_internal_test.go` into `orchestrate`.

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

### Task 4: Add `implementFlags.startFlags()` and `cli.prepareStart`, call it from `RunE` before the Herdr offer in place of `implement.Inspect`, and make `chooseStart` and `printRunPlan`'s new-run branch render the `PreparedStart`. `TestStartPlanCharacterization` passes unedited.

- Added `implementFlags.startFlags()` to map `--profile`, `--max-rounds`, `--pair`, and the role overrides onto
  `orchestrate.StartFlags`.
- Added `cli.prepareStart` and the small `startInputs` wrapper. It loads profiles only when the screen will open,
  builds the catalog for the machine facts, and calls `orchestrate.PrepareStart`.
- `RunE` now calls `prepareStart` where it called `implement.Inspect`, before `maybeOfferHerdrSetup`, and `chooseStart`
  renders the prepared start: a `tui.Selection` plus `Warnings` without a screen, or `PickOptions` with the prepared
  `Plan` and full `Brief` for the screen.
- `printRunPlan`'s new-run branch calls `prepareStart` with `AllowDone` and prints from `Plan`, `Brief`, `Todo`, and
  `Warnings`. The hand-built brief, its `PlanStart` call, and `pairRisk` are gone; `writeWarnings` renders the prepared
  list and `writePairWarnings` now delegates to it for resumes.
- `TestStartPlanCharacterization` passes unedited, and the `cli` and `orchestrate` packages pass.

## Deviations

None.

## Open issues

### Task 3

- `cli` still builds its two `StartInput`s by hand. Task 4 replaces both with `cli.prepareStart` and `PrepareStart`.
- `PrepareStart` requires a non-nil `Changes` store. The CLI caller can pass the `change.Store` it already builds for
  `implement.Inspect`, or `change.NewStore(cfg.ChangesDir(dir))` where only config is at hand.

### Task 4

- `prepareStart` builds its own `change.Store` from `cfg.ChangesDir(dir)` instead of reusing the store `RunE` already
  holds. Both point at the same directory, and `printRunPlan` has only config and dir, so one signature serves both.
- No test yet pins the Herdr ordering the design asks for. `prepareStart` now runs before `maybeOfferHerdrSetup`, so a
  finished or invalid change still fails before the setup offer.
- The resume path still has two copies (`chooseResume` and `printRunPlan`'s resume branch). Phase 3 is where
  `LoadResume`, `Run.Position`, and `positionLabel` replace them.

## Next-phase notes

### Task 3

- `PreparedStart.Brief` stays full when `Flags.SetsRoles` is true; only `StartInput.Brief` is dropped. The screen and
  the warning risk must keep reading the full brief.
- `PreparedStart.Todo` is the brief's own TODO, so `--print` no longer needs `implement.Validate` to find groups, task
  counts, or the next task.
- `PreparedStart.Warnings` is already the list for `Plan.Default().Pair` at the brief's risk. `chooseStart` and
  `printRunPlan` should render it rather than calling `PairWarnings` again.
- `TestPrepareStart` now owns the per-choice matrix for every characterization case. Phase 4 can drop the matching
  assertions from `TestStartPlanCharacterization` case by case.

### Task 4

- `chooseStart` now takes `(ctx, cfg, slug, startInputs, flags)`. `startInputs` embeds `orchestrate.PreparedStart` and
  carries the catalog and refresh closure the screen needs, so do not rebuild the catalog in the resume path.
- Profile loading moved into `prepareStart` and depends on `flags.print`, `flags.noPick`, and the terminal/preview
  checks. A resume still loads its own config and brief.
- `PreparedStart.Warnings` is the single warning list for a new run. Keep rendering it through `writeWarnings` rather
  than calling `PairWarnings` again.

## Files touched

- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/implement/implement.go`
- `internal/implement/implement_test.go`
- `internal/orchestrate/prepare_test.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/startplan_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 4.1s, test 1m17.6s, tidy 100ms; skipped: markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
