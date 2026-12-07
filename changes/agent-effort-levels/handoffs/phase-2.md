# Phase 2: Phase 2: Launchpad, Model Picker, Phase Customizer, and dashboard effort UI

## Done

### Task 4: Add `e` effort cycling (`default → low → medium → high → xhigh → max`) to `roleEditor`…

- Added an `effort` field to `roleEditor`, seeded from `Role.Effort` only when `harness.SupportsEffort` accepts the
  selected harness.
- Added `e` cycling through `default → low → medium → high → xhigh → max → default` and routed it as a no-op for
  harnesses such as `agy`.
- Cleared a role's effort when switching to a harness that cannot apply it, while keeping it through catalog refreshes,
  catalog model confirmation, and custom model entry.
- Rendered the active effort and an `e effort` hint in the picker, and surfaced
  `OpencodeInteractiveEffortWarning` alongside the existing OpenCode model warning.
- Added Bubble Tea tests for cycling, the `agy` no-op and clear, effort preservation through catalog and custom model
  selection, and the OpenCode effort warning.

### Task 5: Render non-empty role effort on Launchpad rows, Phase Customizer cells, boundary picker…

- Appended each role's non-empty effort to its label in `styledRoleLabel`, `RolePills`, and `launchpadModelName`, so the
  Launchpad controls and schedule, boundary picker, and Phase Customizer cells all name the level.
- Appended effort in `RoleLabel` and the dashboard's `roleDisplayName`, so `COMPONENTS` rows and activity lines show the
  same name the pickers do.
- A harness-default role with an effort reads `harness · <effort>` instead of repeating `default`; `agy` and unknown
  harnesses hide a separate effort because their labels or model slugs cannot apply it.
- Added TUI tests for a new run, a resumed roster, mixed-effort run buffers, customizer overrides, boundary rows,
  dashboard component rows, and narrow widths.
- Updated the implement-session, command, and config references to describe effort on rows and the picker's `e` key.

## Deviations

None.

## Open issues

### Task 4

- The Launchpad, Phase Customizer, boundary picker, and dashboard still omit `Role.Effort` from their role labels. That
  is the remaining Phase 2 task.

## Next-phase notes

### Task 4

- Read `Role.Effort` directly on rows that render role identities. `styledRoleLabel`, `launchpadModelName`, and
  `rolePills` currently drop it, and the customizer's `default` comparison already sees effort because roles compare by
  value.
- `roleEditor.effort` is the single source while editing; confirming a role attaches it to the returned
  `orchestrate.Role`. Switching to `agy` clears it intentionally.

### Task 5

- No Phase 2 tasks remain. `shownEffort` is the single gate for showing effort; it hides levels for harnesses that
  `harness.SupportsEffort` rejects.
- The docs budget forced unrelated trims in `docs/concepts/implement-sessions.md`; the removed picker scroll note and
  tier-alias note are not repeated elsewhere.

## Files touched

- `docs/concepts/implement-sessions.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/tui/catalog.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/form.go`
- `internal/tui/model_display.go`
- `internal/tui/model_display_test.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix reused, lint reused, markdown reused, changed: docs/concepts/implement-sessions.md, test 1m0s, tidy 200ms, docs reused; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
