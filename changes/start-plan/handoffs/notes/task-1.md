## Done

- Removed all six `3` round-budget fallbacks in `internal/tui/form.go` (`newRoleForm`, `currentMaxRounds`,
  `syncFinalRoles`, `loadPhase`, `changeStyle`).
- Updated `newRoleForm`, `currentMaxRounds`, and `changeStyle` to take the round budget from the lineup, the options, or
  the selected style without inventing a default.
- Added a `form.currentMaxRounds() < 1` check in `tui.Pick` (`internal/tui/picker.go`) so boundary pickers and start
  screens with no positive budget return an error before starting the program.
- Added `TestPickRejectsZeroBudget` and `TestRoleFormBudgetPrecedence` in `internal/tui/tui_test.go`.

## Deviations

Existing `tui_test.go` tests already passed `maxRounds` or used `testRoles()` (`MaxRounds: 3`), so no existing test
fixtures needed budget updates.

## Open issues

None.

## Next-phase notes

`tui.Pick` now rejects `MaxRounds < 1` up front, so any new or refactored caller in later phases must supply a positive
budget via `Roles.MaxRounds`, `PickOptions.MaxRounds`, or the selected style.
