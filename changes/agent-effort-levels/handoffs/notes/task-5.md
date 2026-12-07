# Task 5: Show role effort on picker rows and the dashboard

## Done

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

None.

## Next-phase notes

- No Phase 2 tasks remain. `shownEffort` is the single gate for showing effort; it hides levels for harnesses that
  `harness.SupportsEffort` rejects.
- The docs budget forced unrelated trims in `docs/concepts/implement-sessions.md`; the removed picker scroll note and
  tier-alias note are not repeated elsewhere.

## Commit

feat(tui): show effort on agent rows

Roles can already carry `#<effort>`, but every picker and the dashboard dropped it, so a worker and reviewer at
different levels looked identical. Label each role with its level so the chosen lineup is visible before and during a
run.
