# Task 4: Add effort cycling to the model picker

## Done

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

## Deviations

None.

## Open issues

- The Launchpad, Phase Customizer, boundary picker, and dashboard still omit `Role.Effort` from their role labels. That
  is the remaining Phase 2 task.

## Next-phase notes

- Read `Role.Effort` directly on rows that render role identities. `styledRoleLabel`, `launchpadModelName`, and
  `rolePills` currently drop it, and the customizer's `default` comparison already sees effort because roles compare by
  value.
- `roleEditor.effort` is the single source while editing; confirming a role attaches it to the returned
  `orchestrate.Role`. Switching to `agy` clears it intentionally.

## Commit

feat(tui): cycle effort in the model picker

Roles can already carry `#<effort>`, but the picker had no way to change it and silently dropped the level on a model
edit. Let a person cycle effort for harnesses that forward it, clear it for slug-encoded harnesses, and show the active
level so the picker matches what the run will request.
