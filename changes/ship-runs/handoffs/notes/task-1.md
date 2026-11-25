## Done

- Replaced `implement.final.land` with `implement.final.ship`, an ordered recipe validated in config: `ask` alone,
  `sign` first, `push` after `merge`, and at most one of `merge`, `checkout`, or `pr`. The old `land` config key is
  rejected with a message naming `final.ship`.
- Saved runs keep the recipe in `RunSettings.Ship`. A run saved with only `land` maps to a one-step recipe, and `none`
  maps to an empty one.
- `cli.ship` replaces `cli.applyLand`. It replays the branch, runs recipe steps through `landSession`, opens the landing
  screen at the first blocking step with that action preselected, and without a terminal stops, keeps the branch, and
  prints the commands that finish the recipe.
- `--print` now shows `ship <steps>`, and the landing screen accepts a preselected action.
- Updated `docs/reference/config.md`, the shipping section of `docs/concepts/orchestrated-runs.md`,
  `docs/reference/commands.md`, **Ship recipe** in `GLOSSARY.md`, and the Overview diagram in `ARCHITECTURE.md`.

## Deviations

- Kept a read-only `land` field on `RunSettings` instead of a custom JSON unmarshaller. `ShipRecipe` maps it to a
  recipe, so old state files keep their behavior while new runs write only `ship`.
- The `merge` step still uses `MergeBranch`, which fast-forwards and otherwise merges. A strict fast-forward belongs
  with the base sync and resync work in later phases.
- A `push` failure prints the finishing command instead of opening the screen, because the screen has no push action.
  A failed `sign`, `pr`, or blocking `merge`/`checkout` does open the screen.

## Open issues

- Phase 4 must move `printRunReport` after `ship` and call `orchestrate.Resync` before the first step.
- After the sync work lands, the `merge` step should be a fast-forward, and the report needs the ship section.
- If a blocking step is finished with a different screen action, `ship` stops and prints the remaining commands rather
  than guessing how to continue.

## Next-phase notes

- Read the resolved recipe from `orchestrate.PolicyFor(run, cfg).Ship`; it already maps legacy saved modes and defaults
  a nil config to `["ask"]`.
- Recipe step names are `config.ShipAsk`, `ShipSign`, `ShipMerge`, `ShipCheckout`, `ShipPush`, and `ShipPR`.
- `applyLandInteractive` still serves `commit --merge|--checkout` directly and is not recipe-aware; leave it for the
  manual commit path.
- Pre-check work can switch on the resolved recipe: `sign` for a `sign` step or `implement.commit = "sign"`, `pr` for a
  `pr` step, and base/upstream checks for `merge` and `push`.

## Commit

Add the ship recipe for finished runs

A run now follows one ordered recipe to leave its branch instead of choosing a single landing mode. The recipe can sign,
merge or check out, push the base, and open a PR in order, and it opens the landing screen only where a person is
needed.
