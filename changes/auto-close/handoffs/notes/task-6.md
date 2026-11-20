## Done

- Updated `ARCHITECTURE.md` (Overview flowchart, Invariants state diagram, and Code map prose line count) to show orchestrated runs auto-closing into an ADR inside the run worktree before landing.
- Updated `docs/concepts/change-lifecycle.md` (Statuses and Steps) to cover `auto_close`, `status` close state reporting, and when `good-vibes done` still applies.
- Updated `docs/concepts/orchestrated-runs.md` to document the `close` checkpoint, auto-close step and soft-failure rollback, `Close:` summary line, `closed: <ADRPath>` landing output, ref/branch cleanup, and main-tree `ChangeCopy` / `StaleChange` protection for auto-closed runs.
- Updated `docs/reference/config.md` (`implement.closeout.auto_close` in the Close-out section) and ran `good-vibes docs generate` to refresh the generated config keys table.
- Verified `docs generate --check`, `docs lint` (0 errors, 2 pre-existing `covers-overlap` warnings), `docs names`, and `docs fences` all pass.

## Deviations

- Trimmed one prose line in the `Code map` section of `ARCHITECTURE.md` to clear a pre-existing `prose` warning that became an error once `ARCHITECTURE.md` was modified.

## Open issues

None.

## Next-phase notes

None.

## Commit

Document automatic run close-out in living docs

Update the architecture diagram, lifecycle and orchestrated-run concepts, and config reference so the living documentation matches automatic ADR creation before landing. Regenerate the config keys table and verify all doc checks pass.
