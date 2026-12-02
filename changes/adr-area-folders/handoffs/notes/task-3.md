# Task 3

## Done

- `gitx.decisionCommits` now reads `git log --name-status -M`, so it sees each path's status instead of a bare name.
- Rename entries at or above 90% similarity are dropped, which covers an `R100` move and a move that only rewrites
  relative links. A code path changed alongside a `docs area sync` commit no longer picks up every ADR.
- Lower-similarity renames keep both ends, so a move that really edits an ADR still ties the slug to the commit. Copies
  keep only their destination.
- Slugs still come from `path.Base`, so an ADR edited at a nested path after a move resolves to the same slug.
- Added a fixture-repo test: code that landed with an ADR keeps it, a move commit's unrelated code gets nothing, and a
  later edit at the new area folder finds the base-name slug.

## Deviations

None.

## Open issues

- The 90% floor is a heuristic. A move that rewrites links in a very short ADR can fall below it and count as an edit,
  tying that slug to the move commit. Raise or replace the threshold if that shows up in practice.
- Renames below the git detection floor appear as a delete plus an add. Both base names count, which matches the old
  behavior but can briefly tie an old slug to a commit that did not touch it.

## Next-phase notes

- `DecisionSlugsForPaths` is unchanged. Only `decisionCommits` changed, so trailers, subjects, and the 200-commit scan
  behave as before.
- The fixture test uses `docs/decisions/{docs,unsorted}/<slug>.md`, which matches the area layout `Place` will write in
  phase 2.
- Any future change to the similarity floor lives in `pureRenameScore` in `internal/gitx/history.go`.

## Commit

Drop pure renames from ADR history lookup

A sync commit moves every ADR, so counting its rename entries tied each slug
to whatever else that commit changed. Status-aware log parsing drops those
moves while still counting real edits at either path.
