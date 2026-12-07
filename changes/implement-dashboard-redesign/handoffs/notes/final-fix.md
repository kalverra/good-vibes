# Final gate fix

## Commit

fix(tui): close hosted Event Log on escape

The hosted dashboard only handled `l`, `q`, and `ctrl+c`, so `esc` silently left the Event Log open even though the design
and the generated key table promised it closes. The hosted key loop now handles `esc`, and the docs and keys comment
match. The unrelated ADR reflow was reverted so the diff touches only this change.

## What changed

- `internal/tui/dashboard.go`: added `case "esc": m.logPane = false` to the hosted key switch.
- `internal/tui/keys.go`: noted that the hosted layout keeps the Event Log toggle, its escape, and quit.
- `internal/tui/tui_test.go`: added `TestDashboardHostedLogToggleClosesOnEscape` beside the existing escape test.
- `internal/cli/reference.go`, `docs/reference/commands.md`, `docs/guides/herdr.md`: documented `esc` in the hosted
  dashboard.
- `docs/decisions/tui/launchpad-start-screen-redesign.md`: reverted to its run-base content so the closed ADR carries no
  formatter churn.
