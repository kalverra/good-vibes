# Task 6: Regenerate derived docs in a lane landing

## Done

- Added `fix.IsDerived`, a config-only match for the main map, any `llms.txt` under the docs root, any `areas/*.txt`
  under it, and the configured nav path. Added `fix.Derived`, which rewrites those files from the merged docs and is
  quiet on a project that keeps no index.
- `landLane` now splits a merge conflict into hand-written paths and derived paths. A conflict only in derived files
  writes the tree, regenerates the index, and lands the phase with no worker turn. A mixed conflict returns only the
  hand-written paths, saves the derived paths beside them, and tells the integration worker to leave the generated
  files alone.
- `IntegrationProblem` carries a `Derived` list so the prompt can name the files and a resume keeps the same context.
  The integration template prints one line for them.
- The `Stager` now takes the docs config and calls `IsDerived`, so staging and merge-time regeneration share one
  predicate instead of the index step's written paths.
- Tests cover the `IsDerived` patterns, idempotent `Derived` runs, a no-index project, two lanes that each add a doc
  and land with no round, and a mixed lane conflict in `shared.txt` plus `docs/llms.txt`. Docs: the lane-landing
  paragraph of `docs/concepts/orchestrated-runs.md`, with the doc's line budget raised to fit it.

## Deviations

- The design says the mixed problem lists only the non-derived paths. It also saves the derived paths in a new
  `IntegrationProblem.Derived` field, because the prompt names them and a resume needs the same line.
- `fix.NewStager` gained a `config.DocsConfig` argument. Using one `IsDerived` predicate, as the task-4 note asked,
  needs the docs config in the stager.

## Open issues

- With `implement.verify.auto_fix = false`, a mixed conflict keeps its derived file marked until someone runs
  `good-vibes fix`; the split only stops the worker being asked to resolve it.

## Next-phase notes

- Task 7 should call `splitConflicts` in `syncBase` and set `IntegrationProblem.Derived` in `beginSyncConflict`, so the
  same prompt line appears for a sync.
- The forecast should drop paths where `fix.IsDerived` is true, then a derived-only forecast draws no warning.
- A derived-only sync should write the merged tree and call `fix.Derived` before `finishSync`, the way `landLane`
  does, so no round is spent.
- All-derived landing regenerates before `tickPhase`, so the checkpoint holds the final index. Any later path that
  writes docs must do the same.

## Commit

Regenerate derived docs when lanes conflict

A merge that only conflicted in generated docs spent a worker turn confirming bytes the index can rebuild. The lane
landing now regenerates those files itself, and a mixed conflict asks the worker only for the hand-written paths.
