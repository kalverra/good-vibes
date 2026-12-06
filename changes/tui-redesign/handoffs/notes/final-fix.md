# Final gate fix handoff

## Done

- Deleted the old roster view from `internal/tui/form.go`: `renderRoster`, `renderPhases`, `phaseWindow`,
  `changePhase`, `selectRow`, and `applyToAll`, along with their exclusive helpers (`renderRunRow`, `runPills`,
  `renderRowBlock`, `rowBlock`, `withMeta`, `groupSuffix`, `phasePills`, `finalPills`, `lineupPills`,
  `labeledReview`, `rowOffset`, `rowCount`, `rowIndex`, `itemCount`, and `addIndex`).
- Also removed the other old start-screen paths that had become test-only: `renderPlan`, `renderPhaseRatingLine`,
  `planWindow`, `nonEmptyLines`, `activeRoster`, `reviewLine`, `reviewSegment`, `phaseRanges`, and
  `reviewersForPhase`.
- Rewrote or deleted every test that called the removed functions. Behavioral coverage now goes through the
  Launchpad and Phase Customizer: `openPhaseRow`/`openFinalRow` select customizer rows, `esc` returns to the
  Launchpad, and the assertions check `Selection`, roster lineups, and packaged cadence values.
- Added `amends: [glossary]` to the accepted proposal, since this change redefines the review-plan, suggested-cadence,
  pair, and hosted-dashboard glossary entries.
- Corrected the boundary-picker docs in `docs/concepts/implement-sessions.md` and `internal/config/defaults.toml`:
  the picker has no preset or phase table, but `c` cycles a phase's cadence and is not offered at the final gate.
  Regenerated `docs/reference/config.md`.

## Deviations

- The reviewer named six functions. I also deleted the old plan/handoff preview and review-line helpers because they
  had the same problem: no production caller, only old-screen tests. This removes the whole dead start-screen layer
  rather than leaving a second test-only path behind.
- Tests now share two small helpers, `openPhaseRow` and `openFinalRow`, that drive the real Phase Customizer
  selection API instead of a test-only navigation shim.

## Open issues

- The Phase Customizer still rebuilds the planned final-gate baseline from a fresh `orchestrate.Draft` on each render.
  A `Draft` gate-reset helper would remove that replan.
- `orchestrate.Draft` still has no rounds setter, so neither the Launchpad nor the Phase Customizer shows an `m rounds`
  control.

## Commit

refactor(tui): drop the old roster view

The old two-pane roster survived only as test-called functions, which kept dead layout code and tests asserting a
screen no one could reach. Removing it leaves the Launchpad and Phase Customizer as the only start-screen paths, and
the boundary docs now name the cadence key the picker actually offers.
