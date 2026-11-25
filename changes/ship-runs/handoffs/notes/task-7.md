# Task 7: Add the ship section to `BuildReport` and `summary.md`

## Done

- `orchestrate.Report` carries a `Ship` section built from `Run.Sync` and the new `Run.Ship`: the base sync tips with resolved and folded files, the branch's commit count and signature state, and the result (merged base tip, checkout or kept branch, pushed base). A PR-only recipe keeps using the existing `pr` row.
- `BuildSummary` renders the same ship section after the final gate. Before ship it names the sync and planned recipe; `cli.ship` records `Run.Ship`, saves it, and rewrites the run-folder summary with the concrete result.
- `cli.ship` tracks each step's outcome in `landSession` (signed, merged head and branch, checkout, push, kept) and records it for every ship path, including `ask` and the no-terminal fallback.
- `runOrchestrated` now prints the run report once, after `ship` returns, so a resync, a merge, and the summary path share one card.
- The run summary section of `docs/concepts/orchestrated-runs.md` names the Ship section and the report order.

## Deviations

- The change-folder `summary.md` cannot carry the concrete result. It is folded into the last checkpoint before ship runs, and editing it after a landing would leave a dirty main checkout. The run-folder copy is refreshed; the change-folder copy keeps the sync and the planned recipe. The design's Ship summary paragraph is corrected to say this.
- The design lists the PR URL as part of the result. The report already had a `pr` row, so a PR-only recipe leaves the ship result line empty; the summary prints `Pull request: #<n> <url>` instead of duplicating the row.
- `Run.Ship` is a new saved field, which the design did not name. `BuildReport` and `BuildSummary` are pure, so the recipe's outcome has to be recorded on the run; it also lets `status` and future views read it.
- `askShip` and `shipRecipe` now return the `landSession`, and `recordShip` runs after each path. Without that, the `ask` screen and the terminal prompt would have no outcome to save.

## Open issues

- Signature state comes from `implement.commit` at ship time (or a `sign` step), not from the commits themselves. A real-commit run whose config changed from `sign` to `unsigned` between start and ship would report unsigned.
- A partially blocked recipe records what ran, but not why it stopped. The next-steps output still names the command that finishes it.
- The run-folder summary is the only copy with the final result after an auto-closed or merged run. The branch's copy keeps the planned recipe, which is accurate for what landed before ship.

## Next-phase notes

- Phase 4 is complete. Close the change with `gv-close`.
- `buildShipReport` in `internal/orchestrate/ship_report.go` is the one place that turns `Run.Sync` and `Run.Ship` into report data; a new view should read it rather than re-deriving the wording.
- `RefreshRunSummary` replaces a section by its `## Ship` heading, so a section added after it keeps its place.

## Commit

Report a run's ship result once

The report now prints after the ship recipe, so one card shows the base sync,
the branch's commits and signature state, and whether the run merged, checked
out, pushed, kept, or opened a PR.
