## Done

- Added `orchestrate.FillRoster` and `StartChoice.FillRoster` in `internal/orchestrate/startplan.go` to fill missing
  phases from `Roles` while preserving prefilled entries, and added `TestFillRoster` in
  `internal/orchestrate/startplan_test.go`.
- Switched `printRunPlan` in `internal/cli/implement.go` to use `choice.FillRoster(brief.Phases)` instead of its hand
  roster fill, and switched `rebuildRoster` in `internal/tui/form.go` to `orchestrate.FillRoster`.
- Dropped the dead `orchestrate.ResolveRoles` fallback in `runOrchestrated` in `internal/cli/implement.go`, requiring a
  non-nil `selection` with either a resume `Plan` or non-empty `Roles.Worker.Harness`.
- Verified `TestStartPlanCharacterization` and all tests in `internal/orchestrate`, `internal/cli`, and `internal/tui`
  pass alongside `golangci-lint` with 0 issues.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`orchestrate.NewDraft` in Phase 3 can reuse `StartChoice.FillRoster` for initial roster population, and
`tui.roleForm.rebuildRoster` can be removed once the form holds a `Draft`.

## Commit

Use shared roster fill in printRunPlan and drop dead fallback

Centralize per-phase roster filling in `orchestrate.FillRoster` so `--print` and the start screen share one rule instead
of drifting. Remove the unreachable `ResolveRoles` fallback in `runOrchestrated` since every caller supplies a selection
with roles or a resume plan.
