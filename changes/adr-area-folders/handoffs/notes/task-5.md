# Task 5

## Done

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

## Deviations

- The design's sequence shows a "rewrote M links" count, but `Relocate` returns paths rather than link spans. The command
  reports "rewrote M files" instead; the per-file list is what a reader can act on.
- The design says `PlanMoves` "drops a stale duplicate whose content matches the placed one". The plan keeps the stale
  path as the move source and writes the bytes Relocate would produce over the placed copy, which removes the duplicate
  even when the move rewrote links. A placed copy with a real edit is skipped so sync never clobbers it.

## Open issues

- `docs area set` and `rename` still rewrite only the area line. They do not relocate files or fix links until the next
  phase wires them to `PlanMoves` and `Relocate`.
- `PlanMoves` leaves a stale duplicate with different content in place. `docs lint`'s `id` rule names both paths, and a
  person must choose which body wins.
- `Relocate` callers supply the sources. `docs area sync` gathers docs files, the changes folder, and root-level
  Markdown; a future close caller must do the same or links outside the docs tree will not follow a move.
- `markdown.Links` reads inline links and reference definitions. Autolinks and bare URLs are not links for this purpose,
  which matches the rewrite rule.

## Next-phase notes

- Wire `set` and `rename` to rescan after the area write, then call `PlanMoves(decisions, changedIDs)` and `Relocate`
  with the same source set the sync command uses.
- Close can keep writing at `Place(slug, area, false)` and call `Relocate` for the ADRs its `replaces` names. `Apply`'s
  worktree rollback already covers those moves.
- The `adr-folder` lint rule can compare `doc.Rel` with `Place(slug, area, replaced)` using `Scan.ReplacedBy`.
- `docs area sync` in a repo with no declared areas flattens nested ADRs back to the root, so the same command repairs a
  config that removed its areas.

## Commit

Sync ADRs into area folders

A flat decisions folder can now migrate itself: sync files each ADR under its area, rewrites relative links so they keep
working, and regenerates the maps. The same command finishes a partial move and flattens a repo that removed its areas.
