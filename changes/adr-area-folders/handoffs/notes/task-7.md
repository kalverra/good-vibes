# Task 7 handoff

## Done

- `docs area set` and `rename` now rescan after writing the area line, plan moves for the ids they changed, relocate the files, rewrite relative links, and regenerate the maps.
- Close plans a move into each replaced ADR's own area `replaced/` folder for every slug in the proposal's `replaces`, applies it after writing the new ADR, and keeps the existing worktree rollback around it.
- `closing.Result` gains `Moved`, `done` prints a `moved` line per path, and the close commit body names the moved ADRs.
- `docs.Scan.RelocateSources` is the one source-set helper for the CLI and close, so both rewrite the same docs, changes files, and root-level Markdown.

## Deviations

- The design names `Result.Moved []string` but not whether it holds sources or destinations. It holds each destination path, sorted, because that is what the `done` line and commit body need to name.

## Open issues

- `Result.Moved` reports destinations only; the old paths stay inside the close plan. A caller that needs both would need a richer result type.
- A `replaces` slug with no ADR in the scan is skipped during close, matching the existing `check` finding. Duplicate ADR ids still fail the close because the move target is ambiguous.
- `set` and `rename` move only the ADRs they rewrote. An ADR hand-moved to the wrong folder still needs `docs area sync`, which is the next task's lint message.

## Next-phase notes

- The `adr-folder` rule can compare `doc.Rel` with `Place(slug, area, replaced)` using `Scan.ReplacedBy`; close has already moved replaced ADRs by the time lint runs after a close.
- The docs task still owns the `done` paragraphs in `commands.md`, the lifecycle and run concepts, and the guide steps that say `set` and `rename` touch only the `area` line.
- The area command help text now says the commands move files and fix links; the documentation set should follow it in the docs task.

## Commit

Relocate ADRs from area commands and close

The area commands wrote the new field but left the file in the old folder, and close left a superseded ADR beside its successor. Filing both through the existing mover keeps folders, links, and maps in step with the front matter.
