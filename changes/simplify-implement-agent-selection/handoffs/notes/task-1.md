# Task 1 notes

## Done

- Role cards, phase rows, final rows, header review summaries, and the model menu now show the concrete model identity:
  `harness · human name`, with a readable id as fallback.
- `rolePills` and `lineupPills` are catalog-aware methods that reuse `styledRoleLabel`, so compact summaries cannot drift
  from role cards.
- `ModelChoice.Label` no longer carries the `(mid)` suffix; the model menu drops the tier tag but keeps provider, router,
  exact-id, price, and quality details.
- Harness defaults read `harness · default`, and unresolved saved tiers read `harness · model unavailable`.
- Updated the picker docs and the `models` command test, and added focused tests for known/unknown names, defaults,
  unresolved tiers, exact ids, multiple reviewers, and narrow truncation.

## Deviations

None.

## Open issues

- `RoleLabel` and `Role.String` deliberately keep their tier-based contracts for live-run diagnostics and non-interactive
  output, per the design.
- An unknown model name falls back to `provider/name` when the id has a provider path, else the bare id. That is the
  readable-id rule used by the role identity.
- The `good-vibes models` output no longer prints tier aliases because it shares `ModelChoice.Label`; its ordering still
  pins configured favorites first.

## Next-phase notes

- Run-scope editing should keep using `f.rolePills` and `styledRoleLabel(role, catalog)`; do not add naming rules to the
  run snapshot, phase rows, or final row.
- The run snapshot and mixed-state labels should reuse the same identity path so an unchanged run scope never looks like
  an edit.
