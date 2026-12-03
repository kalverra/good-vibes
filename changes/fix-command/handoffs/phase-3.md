# Phase 3: Phase 3: Resolve derived-file conflicts in run merges

## Done

### Task 6: Add `fix.IsDerived` and `fix.Derived`, then split the conflict list in `landLane`: an all-derived merge writes the tree, regenerates, and lands with no round, while a mixed merge saves only the non-derived paths and adds the derived-files line to the integration prompt. Tests use two lanes that each add a doc, and one that also conflicts in a Go file. Docs: the lane-landing paragraph of `docs/concepts/orchestrated-runs.md`.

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

### Task 7: Apply the same split in `syncBase` and drop derived paths from the forecast's `Conflicts`, with tests for a base that adds a doc and for a forecast that shows only a real conflict. Docs: the base-sync paragraph of `docs/concepts/orchestrated-runs.md` and the `Conflict forecast` glossary entry.

- `syncBase` now splits a conflicted merge with `splitConflicts`. When every conflicted path is a file the docs index
  writes, it writes the merged tree, calls `fix.Derived`, and moves the run base with no worker turn and no round.
- A mixed sync conflict saves only the hand-written paths on the problem and carries the derived paths in
  `IntegrationProblem.Derived`, so the integration prompt prints the same "leave them alone" line a mixed landing does.
- `forecastFor` drops paths where `fix.IsDerived` is true, so a forecast that only predicts derived files reads clean.
- Tests cover a base that adds its own doc and rewrites the index while the run does the same, a mixed forecast that
  shows only `work.txt`, and a derived-only forecast that shows no conflict. Docs: the base-sync paragraph of
  `docs/concepts/orchestrated-runs.md` and the `Conflict forecast` glossary entry.

## Deviations

### Task 6

- The design says the mixed problem lists only the non-derived paths. It also saves the derived paths in a new
  `IntegrationProblem.Derived` field, because the prompt names them and a resume needs the same line.
- `fix.NewStager` gained a `config.DocsConfig` argument. Using one `IsDerived` predicate, as the task-4 note asked,
  needs the docs config in the stager.

## Open issues

### Task 6

- With `implement.verify.auto_fix = false`, a mixed conflict keeps its derived file marked until someone runs
  `good-vibes fix`; the split only stops the worker being asked to resolve it.

### Task 7

- The mixed sync path inherits the landing behavior: with `implement.verify.auto_fix = false`, the derived file keeps
  its markers until someone runs `good-vibes fix`. The split only keeps the worker from being asked to resolve it.
- `Sync.Resolved` still lists only the problem's hand-written paths, so the final verification summary does not name
  the derived files a mixed sync regenerates.

## Next-phase notes

### Task 6

- Task 7 should call `splitConflicts` in `syncBase` and set `IntegrationProblem.Derived` in `beginSyncConflict`, so the
  same prompt line appears for a sync.
- The forecast should drop paths where `fix.IsDerived` is true, then a derived-only forecast draws no warning.
- A derived-only sync should write the merged tree and call `fix.Derived` before `finishSync`, the way `landLane`
  does, so no round is spent.
- All-derived landing regenerates before `tickPhase`, so the checkpoint holds the final index. Any later path that
  writes docs must do the same.

### Task 7

- Phase 3 is done. A checkpoint rebase that conflicts only in derived files still folds into a sync checkpoint without
  being split; the design leaves that alone on purpose.
- Any later path that writes docs during a sync must regenerate before the checkpoint that records the tree, the same
  way `finishSync` now sees the regenerated files.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/cli/fix.go`
- `internal/fix/derived.go`
- `internal/fix/derived_test.go`
- `internal/fix/stage.go`
- `internal/fix/stage_test.go`
- `internal/orchestrate/forecast.go`
- `internal/orchestrate/forecast_test.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/integration.md`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/sync.go`
- `internal/orchestrate/sync_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: lint 5.5s, markdown 100ms, test 1m24.4s, tidy 0s, docs 500ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
