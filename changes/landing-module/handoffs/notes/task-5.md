# Task 5

## Done

- Added `ship` to the "Entry and flow" diagram with its three jobs: the Ship recipe, landing recovery, and ship state.
- Showed `tui` feeding the landing screen into `ship`, since `tui` renders the model `ship` defines.
- Prose now says `ship` owns the recipe and landing, and that `cli` holds no landing state: it builds adapters and
  renders the outcome.

## Deviations

None.

## Open issues

- The "Git and worktree safety" diagram still labels the path into the main checkout as `commit --merge or
  --checkout`, which is accurate, but it does not name `ship`. No task asked for it.

## Next-phase notes

- Phase 3 deletes the cli land tests and the remaining `ShipScreenForTest` and `ShipWithPublishForTest` helpers. The
  architecture map is already updated for the end state.

## Commit

Document ship as the owner of the landing in the architecture map

The landing logic moved out of cli, so the architecture map needs `ship` to stay true.
