# Phase 1: Phase 1: One round budget source

## Done

### Task 1: Remove the six `3` fallbacks in `tui/form.go`. The form takes its budget from the lineup, the options, or the selected style, and `tui.Pick` returns an error when a boundary picker or start screen would end with `MaxRounds < 1`. Update tests that left the budget unset to pass the config value, and add one test that a zero budget is rejected

- Removed all six `3` round-budget fallbacks in `internal/tui/form.go` (`newRoleForm`, `currentMaxRounds`,
  `syncFinalRoles`, `loadPhase`, `changeStyle`).
- Updated `newRoleForm`, `currentMaxRounds`, and `changeStyle` to take the round budget from the lineup, the options, or
  the selected style without inventing a default.
- Added a `form.currentMaxRounds() < 1` check in `tui.Pick` (`internal/tui/picker.go`) so boundary pickers and start
  screens with no positive budget return an error before starting the program.
- Added `TestPickRejectsZeroBudget` and `TestRoleFormBudgetPrecedence` in `internal/tui/tui_test.go`.

## Deviations

### Task 1

Existing `tui_test.go` tests already passed `maxRounds` or used `testRoles()` (`MaxRounds: 3`), so no existing test
fixtures needed budget updates.

## Open issues

None.

## Next-phase notes

### Task 1

`tui.Pick` now rejects `MaxRounds < 1` up front, so any new or refactored caller in later phases must supply a positive
budget via `Roles.MaxRounds`, `PickOptions.MaxRounds`, or the selected style.

## Files touched

- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/tui_test.go`

## Run log

- Mode:
- Checkpoints: task-1
- Verify: verify passed: lint reused, test reused, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 1
