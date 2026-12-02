# Phase 2: Phase 2: Lay out ADRs by area and migrate a flat folder

## Done

### Task 4: Make `Place` return `<area>/slug.md`, `<area>/replaced/slug.md`, or `unsorted/slug.md` when areas are declared, and reject `areas`, `replaced`, and `unsorted` in `validateAreas`. Have close write the new ADR at `Place(slug, area, false)`.

- `Decisions.Place(slug, area, replaced)` keeps the flat `Root/slug.md` layout when no areas are declared, and otherwise
  returns `Root/<area>/slug.md`, `Root/<area>/replaced/slug.md`, or `Root/unsorted/[replaced/]slug.md` for an empty or
  undeclared area.
- `config.validateAreas` rejects `areas`, `replaced`, and `unsorted` as area names with a reserved-name error.
- `closing.Prepare` loads the proposal and writes the new ADR at `Place(slug, proposal.Meta.Area, false)`.
- `recordPaths` predicts an active change's ADR from the proposal's area, and `snapshotRunMetadata` predicts from
  `proposal.Meta.Area`.
- Tests cover the `Place` layout table, the three reserved names, close into an area folder and into `unsorted`, the
  record's predicted path, and the run snapshot.

### Task 5: Add `markdown.Links`, `Scan.PlanMoves`, and `docs.Relocate` (outbound and inbound link rewrite, write-then-remove, empty-folder cleanup), and expose them as `good-vibes docs area sync [--dry-run]`, which regenerates the indexes after moving.

- `markdown.Links` returns the byte span of every inline-link and reference-definition destination, skipping code spans,
  fences, HTML comments, and generated regions.
- `Scan.PlanMoves` compares each ADR with `Place`, filters by ADR id when asked, skips files already in place, and
  finishes a partial move when the stale copy and the placed copy hold the same bytes.
- `docs.Relocate` resolves every outbound and inbound relative link, writes the new bodies first, removes the old paths,
  cleans up empty folders, and returns every path it wrote or removed.
- `good-vibes docs area sync [--dry-run]` plans the moves, rewrites links across the docs tree, changes folder, and
  root-level Markdown, then regenerates the indexes. A second sync is a no-op.
- Tests cover link parsing, the move plan for area, replaced, unsorted, filtered, flat, and partial cases, the link
  rewrite and folder cleanup, dry run, index regeneration, and the no-op rerun.

### Task 6: Docs: document `docs area sync` and the folder layout in `docs/reference/commands.md`, `docs/reference/doc-front-matter.md`, and `docs/reference/config.md` (reserved area names), and add sync as the migration step in `docs/guides/reorganize-adr-areas.md`.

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

### Task 4

- The design does not say where the area for `recordPaths`' predicted path comes from. It reads the proposal's front
  matter and falls back to an empty area when the proposal cannot be parsed, because a record only reads a proposal's
  body and body-only fixtures are valid today.

### Task 5

- The design's sequence shows a "rewrote M links" count, but `Relocate` returns paths rather than link spans. The command
  reports "rewrote M files" instead; the per-file list is what a reader can act on.
- The design says `PlanMoves` "drops a stale duplicate whose content matches the placed one". The plan keeps the stale
  path as the move source and writes the bytes Relocate would produce over the placed copy, which removes the duplicate
  even when the move rewrote links. A placed copy with a real edit is skipped so sync never clobbers it.

## Open issues

### Task 4

- `Place` ignores `replaced` in a flat repo, as the layout section says. Close still passes `false`, so no ADR moves
  into a `replaced/` folder until phase 3.
- This task writes new ADRs in area folders but does not move the existing flat ones. Until the next task's `docs area
  sync` runs, a repo with areas can hold ADRs both at the root and in area folders; `Find` still resolves both.
- `pr-body` for an active change predicts the proposal's area folder. A closed change resolves its actual path, so the
  prediction only matters before close or when a change folder lingers without its ADR.

### Task 5

- `docs area set` and `rename` still rewrite only the area line. They do not relocate files or fix links until the next
  phase wires them to `PlanMoves` and `Relocate`.
- `PlanMoves` leaves a stale duplicate with different content in place. `docs lint`'s `id` rule names both paths, and a
  person must choose which body wins.
- `Relocate` callers supply the sources. `docs area sync` gathers docs files, the changes folder, and root-level
  Markdown; a future close caller must do the same or links outside the docs tree will not follow a move.
- `markdown.Links` reads inline links and reference definitions. Autolinks and bare URLs are not links for this purpose,
  which matches the rewrite rule.

### Task 6

- `docs area set` and `rename` prose still says they rewrite only the `area` line, because they do not relocate files
  yet. Phase 3 changes that behavior and phase 4 updates the guide steps.
- The `done` paragraph in `commands.md` still says the ADR lands at `docs/decisions/<slug>.md`. Phase 3's docs task owns
  that update, as the design says.
- No `adr-folder` lint rule exists yet, so the new prose never promises lint catches a folder and `area` that disagree.

## Next-phase notes

### Task 4

- `Scan.PlanMoves` should use the same `Place` logic, including mapping an empty or undeclared area to `unsorted`.
- Anything that builds a `docs.Decisions` without `DecisionsFor`, such as a trial-mode redirect, must carry the declared
  `Areas` as well as `Root`, or `Place` silently returns the flat layout.
- The `adr-folder` lint rule can compare `doc.Rel` with `Place(slug, area, replaced)` once it has `Scan.ReplacedBy`.
- Config now rejects the three reserved names, so the docs task in this phase can document them as settled.
- Tests that count ADRs by globbing `docs/decisions/*.md` will miss area folders. Prefer `Scan.ADRs()` or a recursive
  walk.

### Task 5

- Wire `set` and `rename` to rescan after the area write, then call `PlanMoves(decisions, changedIDs)` and `Relocate`
  with the same source set the sync command uses.
- Close can keep writing at `Place(slug, area, false)` and call `Relocate` for the ADRs its `replaces` names. `Apply`'s
  worktree rollback already covers those moves.
- The `adr-folder` lint rule can compare `doc.Rel` with `Place(slug, area, replaced)` using `Scan.ReplacedBy`.
- `docs area sync` in a repo with no declared areas flattens nested ADRs back to the root, so the same command repairs a
  config that removed its areas.

### Task 6

- Phase 3's docs task also owns `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`,
  `docs/reference/config.md` (`auto_close`), `docs/reference/commands.md` (`done`), and adding `adr-folder` to the lint
  rules in `doc-front-matter.md`.
- When `set` and `rename` start relocating, update guide step 5 and the agent-flow paragraph so they no longer say the
  commands touch only the `area` line.
- `docs area sync` already regenerates the maps, so the guide's `docs index` step remains a confirmation rather than a
  required follow-up.

## Files touched

- `docs/guides/reorganize-adr-areas.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/change/record.go`
- `internal/change/record_test.go`
- `internal/cli/docs_area_test.go`
- `internal/cli/docs_cmds.go`
- `internal/closing/prepare.go`
- `internal/closing/prepare_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/docs/decisions.go`
- `internal/docs/decisions_test.go`
- `internal/docs/relocate.go`
- `internal/docs/relocate_test.go`
- `internal/markdown/links.go`
- `internal/markdown/links_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: markdown 100ms, docs 300ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
