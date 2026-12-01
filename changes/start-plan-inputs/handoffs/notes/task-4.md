# Task 4: One prepared start in the CLI

## Done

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

- `prepareStart` builds its own `change.Store` from `cfg.ChangesDir(dir)` instead of reusing the store `RunE` already
  holds. Both point at the same directory, and `printRunPlan` has only config and dir, so one signature serves both.
- No test yet pins the Herdr ordering the design asks for. `prepareStart` now runs before `maybeOfferHerdrSetup`, so a
  finished or invalid change still fails before the setup offer.
- The resume path still has two copies (`chooseResume` and `printRunPlan`'s resume branch). Phase 3 is where
  `LoadResume`, `Run.Position`, and `positionLabel` replace them.

## Next-phase notes

- `chooseStart` now takes `(ctx, cfg, slug, startInputs, flags)`. `startInputs` embeds `orchestrate.PreparedStart` and
  carries the catalog and refresh closure the screen needs, so do not rebuild the catalog in the resume path.
- Profile loading moved into `prepareStart` and depends on `flags.print`, `flags.noPick`, and the terminal/preview
  checks. A resume still loads its own config and brief.
- `PreparedStart.Warnings` is the single warning list for a new run. Keep rendering it through `writeWarnings` rather
  than calling `PairWarnings` again.

## Commit

Route start through one prepared input

The start screen and `--print` each assembled a plan input and decided the finished-TODO and role-override rules on
their own. One prepared start gives both renderings the plan, brief, TODO, and warnings from a single read of disk, and
keeps failures ahead of the Herdr setup offer.
