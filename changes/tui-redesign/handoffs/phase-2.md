# Phase 2: Phase 2: Redesign the start screen into Launchpad, Phase Customizer, and Model Picker

## Done

### Task 2: Refactor `roleForm` in `internal/tui/form.go` to default to the single-column Launchpad…

- `roleForm` now defaults to a single-column Launchpad with a shared header bar, preset switcher, run-wide worker, reviewer, cadence, and optional team-count rows, a two-line next-task preview, and a plain footer.
- Launchpad keys are `←/→` preset, `w` worker, `r` reviewer, `c` cadence across every phase, `t` (plus `+`/`-`) teams, `a`/`d` reviewer add/remove, `enter`/`s` start or resume, and `esc` cancel.
- Single-session and resume previews use the Launchpad; the single-session view hides reviewers, cadence, and teams. The `PickForPhase` boundary picker keeps its existing single-column card flow.
- Removed the two-pane master-detail rendering and its focus tests. Phase rows, the final gate row, and the phase window remain for the boundary picker and the upcoming customizer.
- Low ratings stay quiet through `ratingStyle`, resolving the open tone mismatch from task 1. Updated the affected tests.

### Task 3: Add the on-demand Phase Customizer table (`p`) in `internal/tui/form.go` (one aligned…

- Added the on-demand Phase Customizer (`p`) with an aligned `#` / `PHASE` / `RISK` / `BUILD` / `REVIEW` table, muted `default` cells, accented `*` overrides, a divider and `Final gate` row, and a two-line selected-row context footer.
- Customizer keys edit the selected row directly: `↑/↓` select, `w` worker, `r` reviewer, `c` cadence, `x` reset to the run baseline, `s`/`enter` start, and `esc` returns to the Launchpad.
- The Launchpad footer now promises `p phases` whenever the table has rows; single-session runs still hide it.
- Restyled `roleEditor` as a `Select <target>` model picker with aligned `MODEL`, `PROVIDER`, `COST (in/out)`, `IQ`, and `SPEED` columns, plus the existing compact row below the table's readable width.
- Added tests for customizer open/close, overrides and reset, the final gate row, one-phase runs, picker target labels, aligned columns, and width bounds at 80/100/180 columns.

### Phase review fix

- `esc` in the Phase Customizer now saves the current row, restores the change's current phase, and calls `initScope`, so the Launchpad returns to the run (or the resume's final gate) with `runRoles` reloaded. `w`/`r`/`a`/`d` edit the run lineup again instead of the last table row.
- `t` now cycles the team count and wraps to one after the widest group; `t` shares one key case with `=`/`+`, and `-` still stops at one.
- Deleted the unreachable `focusHeader` pane: its `handleKey` left/right and `+`/`-` branches, `focusOrder` entry, `enter` case, `escape` start-screen case, and the pair-opens-on-header assignment are gone.
- Extracted `overrideCell` for the four accented `*` cells and `openEditor` for the provisional-reviewer branch shared by the Launchpad and the Phase Customizer.
- `renderCustomizerTable` now computes the run baseline and the planned final gate once per render and passes them down, instead of rescanning every phase per row and replanning the gate per cell.
- Tests now assert the post-`esc` scope, current phase, Cadence row, and run-wide `w` edit after a phase row and after the gate row, keep a gate resume on the gate across a customizer round trip, and cover `t` wrapping, `-` stopping at one, and the resulting `Selection.Teams`.

## Deviations

### Task 2

- The design footer lists `p phases` and `m rounds`; this task binds neither. `p` belongs to the next task's Phase Customizer, and `orchestrate.Draft` has no round-budget setter. The footer names the keys that work now.
- The boundary picker still uses its existing card layout instead of the Launchpad row grammar. The task scoped it to keep working, and changing it without the customizer would leave its tests asserting a view that no longer exists.
- `renderHeader` now renders the Launchpad header block instead of the old bordered metadata box. Tests that called it were updated to the calm header.

### Task 3

- The task named tests in `internal/tui/tui_test.go`, but two existing model-menu assertions in `internal/tui/model_display_test.go` expected the provider tag inside the model cell. They now assert the separate `PROVIDER` column; the behavior they protect is unchanged.
- The design says default cells match the run default. The table compares worker and reviewers with the run-wide values and cadence with the cadence most phases share, so editing one phase does not mark every row as an override. A non-planning one-phase run compares and resets against the selected preset instead.

## Open issues

### Task 2

- The Launchpad shows override counts but cannot edit a single phase yet; `p` and per-phase rows arrive in the next task.
- The boundary picker still shows provider, price, IQ, and speed cards, which the design keeps only in the Model Picker. A later pass should decide whether to fold it into the row grammar.
- `m rounds` has no backing `Draft` setter. Add one before exposing a rounds control.
- The old `focus`/`scopeRun` state remains for the boundary picker and final-gate edits. The Phase Customizer should reuse `scopePhase` and the roster helpers rather than adding a second selection state.

### Task 3

- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen with an `All phases` row. They need a docs pass before this change closes.
- The `PickForPhase` boundary picker still uses the old card layout with provider, price, IQ, and speed. The design wants it folded onto the Launchpad row grammar; that was deferred from task 2.
- `m rounds` still has no `orchestrate.Draft` setter, so no rounds control appears in the Launchpad or customizer.
- The final gate's baseline is recomputed from a fresh `Draft` on each render. That keeps reset correct without new orchestration APIs, but a future gate-reset method would simplify it.

### Phase review fix

- The planned final-gate baseline is still rebuilt from a fresh `Draft` once per render. A `Draft` gate-reset helper would remove the remaining replan.
- `m rounds` still has no `orchestrate.Draft` setter, so neither the Launchpad nor the Phase Customizer shows a rounds control.
- The `PickForPhase` boundary picker still uses the old card layout; it was deferred from task 2 and remains a docs/close-out item.

## Next-phase notes

### Task 2

- Reuse `renderOptionRow`, `padRight`, `roleIdentity`, `launchpadRoles`, `runCadence`, `applyRunCadence`, and `runCadenceNote` for the customizer. `cadenceDisplay` already words the Launchpad cadence values.
- `renderPhases`, `renderRoster`, and `phaseWindow` still work and are the starting point for the aligned phase table; the task expects the table to replace the row blocks.
- `openLaunchpadEditor` opens the model picker for a run-wide worker or reviewer, including the provisional first-reviewer case. The next task should restyle `roleEditor` into the aligned Model Picker without changing that entry path.
- Keep the `p` key unbound until the Phase Customizer exists so the footer never promises a dead action.

### Task 3

- The dashboard can now use `renderHeaderBar`, `renderFooterHints`, `statusStyle`, `riskStyle`, and the quiet `readBadgeStyle`/`editBadgeStyle`/`bashBadgeStyle` helpers from task 1.
- Keep the customizer start-screen-only. The boundary picker has its own `focus`/`scope` path and should be migrated separately so its tests do not assert a view that no longer exists.
- If a docs task lands, update `implement-sessions.md` before the close-out rather than after the ADR.

### Phase review fix

- The start screen has no header focus state left. Only `focusAgents` and `focusPhases` remain, and they are used by the boundary picker; the Launchpad reads a single run scope.
- Team count cycling wraps upward; do not describe the count as clamped at the widest group in the dashboard footer or docs.
- The customizer `esc` path is the only place that resets start-screen scope outside construction, so reuse `initScope` rather than copying its branches.

## Files touched

- `internal/tui/form.go`
- `internal/tui/model_display_test.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3, phase-2-review-2
- Verify: verify passed: gv-fix 800ms, lint 3.4s, markdown 0s, test 27.4s, tidy 0s, docs 500ms; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 2 of 2; verify failures: 0
