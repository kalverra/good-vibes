# Phase 1: Phase 1: Show concrete agent identities

## Done

### Task 1: Route model-menu, role-card, phase-row, final-row, and review-summary labels through catalog-backed concrete model names; retain tier-based role selection and secondary model telemetry. Add tests for known and unknown names, defaults, unresolved tiers, exact ids, multiple reviewers, and narrow rendering.

- Role cards, phase rows, final rows, header review summaries, and the model menu now show the concrete model identity:
  `harness · human name`, with a readable id as fallback.
- `rolePills` and `lineupPills` are catalog-aware methods that reuse `styledRoleLabel`, so compact summaries cannot drift
  from role cards.
- `ModelChoice.Label` no longer carries the `(mid)` suffix; the model menu drops the tier tag but keeps provider, router,
  exact-id, price, and quality details.
- Harness defaults read `harness · default`, and unresolved saved tiers read `harness · model unavailable`.
- Updated the picker docs and the `models` command test, and added focused tests for known/unknown names, defaults,
  unresolved tiers, exact ids, multiple reviewers, and narrow truncation.

### Task 2: Docs: update the implement-session and orchestrated-run descriptions and examples so picker identities contain no tier or generic model badges.

- `docs/concepts/implement-sessions.md` now says picker identities never print a tier alias or a generic `model` badge,
  alongside the concrete role, phase, final-row, and review-summary names.
- `docs/concepts/orchestrated-runs.md` states that role cards, phase and final rows, and the review summary show the
  concrete model identity rather than a tier alias or generic badge.
- The orchestrated-run example now describes the model editor accurately: configured favorites by concrete model name,
  discovered models, a harness-default row, and a custom model-id field.

## Deviations

None.

## Open issues

### Task 1

- `RoleLabel` and `Role.String` deliberately keep their tier-based contracts for live-run diagnostics and non-interactive
  output, per the design.
- An unknown model name falls back to `provider/name` when the id has a provider path, else the bare id. That is the
  readable-id rule used by the role identity.
- The `good-vibes models` output no longer prints tier aliases because it shares `ModelChoice.Label`; its ordering still
  pins configured favorites first.

### Task 2

- The picker docs landed in Task 1's doc pass, so this task refined and completed the wording rather than introducing
  the first concrete-name examples.
- Historical ADRs in `docs/decisions/` still quote the old `[mid]` and `[top]` pills; they describe past changes and were
  left alone.

## Next-phase notes

### Task 1

- Run-scope editing should keep using `f.rolePills` and `styledRoleLabel(role, catalog)`; do not add naming rules to the
  run snapshot, phase rows, or final row.
- The run snapshot and mixed-state labels should reuse the same identity path so an unchanged run scope never looks like
  an edit.

### Task 2

- Keep picker docs tied to `styledRoleLabel` and `rolePills`; run-scope work must not add a second naming path or print a
  tier alias in a new summary.

## Files touched

- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/models_test.go`
- `internal/tui/catalog.go`
- `internal/tui/form.go`
- `internal/tui/model_display.go`
- `internal/tui/model_display_test.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
