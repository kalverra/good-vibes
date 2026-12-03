# Task 7: Regenerate derived docs in a base sync

## Done

- `syncBase` now splits a conflicted merge with `splitConflicts`. When every conflicted path is a file the docs index
  writes, it writes the merged tree, calls `fix.Derived`, and moves the run base with no worker turn and no round.
- A mixed sync conflict saves only the hand-written paths on the problem and carries the derived paths in
  `IntegrationProblem.Derived`, so the integration prompt prints the same "leave them alone" line a mixed landing does.
- `forecastFor` drops paths where `fix.IsDerived` is true, so a forecast that only predicts derived files reads clean.
- Tests cover a base that adds its own doc and rewrites the index while the run does the same, a mixed forecast that
  shows only `work.txt`, and a derived-only forecast that shows no conflict. Docs: the base-sync paragraph of
  `docs/concepts/orchestrated-runs.md` and the `Conflict forecast` glossary entry.

## Deviations

None.

## Open issues

- The mixed sync path inherits the landing behavior: with `implement.verify.auto_fix = false`, the derived file keeps
  its markers until someone runs `good-vibes fix`. The split only keeps the worker from being asked to resolve it.
- `Sync.Resolved` still lists only the problem's hand-written paths, so the final verification summary does not name
  the derived files a mixed sync regenerates.

## Next-phase notes

- Phase 3 is done. A checkpoint rebase that conflicts only in derived files still folds into a sync checkpoint without
  being split; the design leaves that alone on purpose.
- Any later path that writes docs during a sync must regenerate before the checkpoint that records the tree, the same
  way `finishSync` now sees the regenerated files.

## Commit

Regenerate derived docs during a base sync

A base sync that only conflicted in generated docs spent an integration round confirming bytes the index can rebuild.
The sync now regenerates those files itself, and a mixed conflict asks the worker only for the hand-written paths.
