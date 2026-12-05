# Task 1 note

## Done

- Added `templates.HighLevelStarter` and moved `TitleFromSlug` into `templates`; `init` and `uninstall` render high-level starters through the shared helper.
- Added `docs.IsStarter`, which treats an absent file or a whitespace-only difference from the rendered starter as a starter.
- `docs.GuardOnDisk` now skips a doc with a missing or still-starter `before` copy, and returns a render error instead of silently passing a bad template.
- Added docs, check, and final-gate tests for first fill, CRLF/reflow, missing-at-HEAD, committed-fill edits, deletion, and no-template guards.
- Updated the guard text in `docs/reference/change-files.md` and `docs/reference/config.md`, and added the `Starter doc` glossary term.

## Deviations

None.

## Open issues

- A starter rendered by an older binary that no longer matches the current template stays guarded, as the design anticipated.
- A partial first fill is committed as filled; the `gv-adopt` skill in a later phase is the mitigation.

## Next-phase notes

Phase 2 can build on the same docs/check load path. No new sentinel or printer changes were made here.

## Commit

feat(docs): Skip guard on starter high-level docs

A freshly initialized high-level doc is still its template, so editing it before the first real fill should not need an accepted change that amends it. The guard now compares against the same rendered starter `init` writes, ignoring whitespace, and keeps the old rule once a filled copy is committed.
