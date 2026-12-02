# Task 6 handoff

## Done

- `docs/reference/commands.md` names `docs area sync [--dry-run]` in the generated table and explains the area folder
  layout: live ADRs under `<area>/`, replaced ADRs under `<area>/replaced/`, and unsorted ADRs under `unsorted/`.
- `docs/reference/doc-front-matter.md` says where a decision doc sits with and without declared areas, including the
  optional `replaced/` level and the `unsorted/` fallback.
- `docs/reference/config.md` documents the reserved `areas`, `replaced`, and `unsorted` names and that config rejects
  them, with a pointer to `docs area sync`.
- `docs/guides/reorganize-adr-areas.md` adds sync as step 7 with a dry run first, moves the maps step to step 8, and
  adds `internal/docs/relocate.go` to the guide's `covers`.
- Regenerated `commands-docs`; `good-vibes docs lint` and `rumdl check` pass on the changed docs.

## Deviations

None.

## Open issues

- `docs area set` and `rename` prose still says they rewrite only the `area` line, because they do not relocate files
  yet. Phase 3 changes that behavior and phase 4 updates the guide steps.
- The `done` paragraph in `commands.md` still says the ADR lands at `docs/decisions/<slug>.md`. Phase 3's docs task owns
  that update, as the design says.
- No `adr-folder` lint rule exists yet, so the new prose never promises lint catches a folder and `area` that disagree.

## Next-phase notes

- Phase 3's docs task also owns `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`,
  `docs/reference/config.md` (`auto_close`), `docs/reference/commands.md` (`done`), and adding `adr-folder` to the lint
  rules in `doc-front-matter.md`.
- When `set` and `rename` start relocating, update guide step 5 and the agent-flow paragraph so they no longer say the
  commands touch only the `area` line.
- `docs area sync` already regenerates the maps, so the guide's `docs index` step remains a confirmation rather than a
  required follow-up.

## Commit

Document ADR area folders and docs area sync

The docs described a flat decisions folder and had no sync command, so readers could not tell where an area files its
ADRs or how to migrate an existing flat folder. These updates record the layout, the reserved folder names, and sync as
the migration and repair step.
