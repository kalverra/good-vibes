# Task 3 notes

## Done

- Added one `assignmentScope` state to `roleForm` for run, phase, and final editing. A multi-phase orchestrated start
  now opens on the **All phases** row with the Agents pane focused and the worker under the cursor; a one-phase run
  focuses the same controls without a redundant row. Single-session and boundary pickers keep their existing flow. Run
  scope uses a `runRoles` snapshot and, on a confirmed edit, copies the worker and reviewers to every phase while
  preserving each phase's cadence, clearing its profile marker, and replanning the inherited final gate.
- Scoped cadence and `A` to phase scope only. The final row keeps its independent editing behavior. Submitting builds
  the current roles from the roster entry for the phase about to run, so an unchanged run scope cannot replace a mixed
  resume lineup.
- Made the start-screen footer wrap at the terminal width so the longer run-scope hints stay readable in narrow layouts.
- Added tests for the common run setup, bulk worker/reviewer updates, inherited final replanning, per-phase edits,
  explicit final overrides, reviewer add/remove, duplicate validation, one-phase layout, focus order, and narrow
  rendering. Existing layouts and picker tests were updated to the new initial focus and tab order.

## Deviations

None.

## Open issues

- Mixed cards for by-effort and resumed rosters are not labeled yet. Run scope currently snapshots the first available
  phase; the next task should add **mixed across phases** markers without unifying the saved roster.
- A confirmed run-wide edit still uses `recomputeFinal`'s resume path, which does not replan an inherited final lineup
  on a resumed run. The next task should update that path and assert the returned resume plan keeps its run id, current
  roles, roster, final lineup, and teams.
- `applyCatalog` now avoids writing the roster while run or final scope is active. The next task should cover discovery
  refresh end to end so labels change without touching roles, roster entries, profile markers, or ownership.
- Docs were not changed here because the third Phase 2 task owns the run-wide selection documentation.

## Next-phase notes

- Keep `scope` as the only assignment source. Phase scope still loads and saves through `f.roles`; run scope uses
  `f.runRoles`; final scope uses `f.finalRoles`.
- `runScopeForm` and `lastPhaseFinalPlan` in `internal/tui/tui_test.go` build a two-phase roster with different cadences
  and an inherited final gate, which is a useful starting point for mixed/resume tests.
- `focusOrder` is now Agents, Phases, Header, matching the design's “tab moves from the initial agent controls to the
  phase list.” Tests that walked panes in the old order were updated.
