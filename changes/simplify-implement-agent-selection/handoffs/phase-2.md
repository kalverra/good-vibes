# Phase 2: Phase 2: Make run-wide assignment the default

## Done

### Task 3: Add the run/phase/final assignment scope, an initially focused All phases worker-and-reviewer editor, and bulk agent updates that preserve cadence and replan inherited final agents. Test the common setup, optional per-phase edits, explicit final overrides, reviewer management, focus, and narrow layouts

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

### Task 4: Preserve mixed by-effort and resumed lineups until a person confirms a run-wide edit, keep current-phase result roles and resume-plan metadata correct, and leave single-phase and boundary pickers unchanged. Cover style changes, discovery refresh, cancellation, unchanged submission, and validation with integration-level picker tests

- Run scope now detects when saved phases do not share one worker or reviewer list and marks the **All phases** row and
  role cards **mixed across phases**. It snapshots the first available phase for editing, warns before an edit, and an
  editor opened from a mixed card says the confirmation applies the run lineup to every phase.
- Constructing the form, moving between scopes, receiving discovery, canceling, and submitting unchanged leave the mixed
  roster alone. A style change deliberately rebuilds a fresh prefilled roster and run snapshot. A confirmed run-wide
  edit replaces workers and reviewers on every phase, preserves cadence, clears profile markers, and replans the new
  run's inherited final gate.
- A resumed run now replans an inherited final gate after a confirmed run-wide edit: the worker follows the last
  applicable phase and the reviewers follow the run. Explicit final workers or reviewer lists stay independent. The
  returned resume plan keeps its run id, current-phase roles, roster, final lineup, final verify, and teams.
- Added integration-level picker tests for mixed run display and preservation, mixed edits, editor cancellation,
  duplicate-reviewer validation, resume unchanged submission, resume final replanning, explicit final survival,
  current-phase roles when phase 2 is next, discovery refresh with an open editor, style changes, cancellation, and
  single-phase/boundary forms.

### Task 5: Docs: document run-wide agent selection as the default, individual phases and the final gate as exceptions, and the behavior of mixed saved rosters; update the implement reference and key hints that describe the old initial flow

- Documented run-wide agent selection as the default: a multi-phase orchestrated run opens on **All phases** with the
  agents pane focused and the worker under the cursor, the right pane reads **Run Assignment**, and `tab` moves from the
  agent controls to the phase list.
- Documented individual phases and the final gate as the exceptions: a phase edit changes only that phase and keeps `c`
  and `A`, while an explicit final worker or reviewer list stays independent of later run-wide edits. A one-phase run
  focuses the same controls without a redundant All phases row.
- Documented mixed by-effort and resumed rosters: the run row and cards read `mixed across phases`, opening, navigating,
  refreshing discovery, canceling, and starting unchanged leave the saved lineup alone, and a confirmed run-wide edit
  replaces every phase's agents, keeps cadence, clears profile markers, and replans an inherited final gate.
- Updated the implement reference, config reference, session and orchestrated-run concepts, and README key hints that
  still said `tab` moved between phases and `A` was the primary way to edit the run.

## Deviations

None.

## Open issues

### Task 3

- Mixed cards for by-effort and resumed rosters are not labeled yet. Run scope currently snapshots the first available
  phase; the next task should add **mixed across phases** markers without unifying the saved roster.
- A confirmed run-wide edit still uses `recomputeFinal`'s resume path, which does not replan an inherited final lineup
  on a resumed run. The next task should update that path and assert the returned resume plan keeps its run id, current
  roles, roster, final lineup, and teams.
- `applyCatalog` now avoids writing the roster while run or final scope is active. The next task should cover discovery
  refresh end to end so labels change without touching roles, roster entries, profile markers, or ownership.
- Docs were not changed here because the third Phase 2 task owns the run-wide selection documentation.

### Task 4

- A resumed plan has no flag that says whether the final worker was inherited or explicitly configured. The form infers
  inheritance by comparing the saved final worker with the last applicable phase's worker, while reviewers use
  `FinalLineup.ReviewersFrom`. A configured final worker that exactly equals the last phase worker would be treated as
  inherited.
- Phase-scope `A` on a resumed run still uses plain `recomputeFinal`, so it leaves a saved inherited final untouched.
  The design scopes final replanning to a confirmed run-wide edit, and `A` keeps its existing phase behavior.

## Next-phase notes

### Task 3

- Keep `scope` as the only assignment source. Phase scope still loads and saves through `f.roles`; run scope uses
  `f.runRoles`; final scope uses `f.finalRoles`.
- `runScopeForm` and `lastPhaseFinalPlan` in `internal/tui/tui_test.go` build a two-phase roster with different cadences
  and an inherited final gate, which is a useful starting point for mixed/resume tests.
- `focusOrder` is now Agents, Phases, Header, matching the design's “tab moves from the initial agent controls to the
  phase list.” Tests that walked panes in the old order were updated.

### Task 4

- Keep `runRoles` as the snapshot and `runWorkerMixed`/`runReviewersMixed` as display state. They must never write the
  roster; only `applyRunEdit` writes after a confirmation.
- `applyRunEdit` now calls `recomputeFinalAfterRunEdit`, which is the seam that distinguishes a resume's inherited final
  from an explicit one. New runs still plan from the style.
- `finalWorkerFromRun` is cleared when a person edits the final worker and recomputed when a style or resume final is
  adopted. Do not persist it or expose it through `PickOptions`.
- The mixed test helpers (`mixedRoster`, `mixedRunScopeForm`, `resumedMixedForm`, `resumedMixedFormAt`) cover by-effort
  and resume shapes and are ready for the docs task to reference from the picker behavior.
- Docs remain for the third Phase 2 task: run-wide selection is the default, individual phases and the final gate are
  exceptions, and mixed saved rosters are labeled rather than unified.

### Task 5

- The picker flow is now described in `docs/concepts/orchestrated-runs.md#picking-agents`,
  `docs/concepts/implement-sessions.md#before-it-starts`, `docs/reference/commands.md` under `implement`,
  `docs/reference/config.md`, and the README orchestrated-run paragraph. Keep those five places in step when scope keys
  or the initial focus change.
- Historical ADRs in `docs/decisions/` still describe the picker as it was when they were written; they were left alone.

## Files touched

- `README.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/tui/form.go`
- `internal/tui/tui_test.go`

## Run log

- Mode:
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: docs 500ms; skipped: lint (no matching files), test (no matching files), mod (no matching
  files)
- Rounds used: 1 of 2; verify failures: 0
