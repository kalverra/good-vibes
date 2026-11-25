---
slug: ship-runs
run: 20261125-163945-ship-runs
outcome: done
generated: 2026-11-25T18:20:30Z
---

# Run summary: ship-runs

## Outcome

- Status: done
- Branch: ship-runs
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 8
- Duration: 1h36m
- Cost: $2.99
- Fresh input tokens: 1553540
- Cache read tokens: 110679315
- Cache write tokens: 131825
- Output tokens: 487008

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 110600598 | $1.69 |
| claude-opus-5-5 | 2251090 | $1.30 |

## Phases

### Phase 1: Ship recipe and its pre-checks

Tasks:

- [x] Replace `implement.final.land` with `implement.final.ship`: validate the step order, read a saved `land` as a recipe, and run the steps in order in `cli.ship` through `landSession`, opening the landing screen at a blocking step and printing the finishing command without a terminal. Update `docs/reference/config.md` and the landing section of `docs/concepts/orchestrated-runs.md`, add **Ship recipe** to `GLOSSARY.md`, and amend the Overview diagram in `ARCHITECTURE.md` so land and publish read as one ship step.
- [x] Add `BuiltinCheck` to `implement.PreCheckOptions` and the recipe checks: the signing probe, provider readiness with remote and base, and the base branch and upstream for `merge` and `push`. Document them in the readiness checks section of `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 22m48s, $0.41, 28364207 input / 113205 output / 28014064 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Replace `implement.final.land` with `implement.final.ship`: validate the step order, read a saved `land` as a recipe, and run the steps in order in `cli.ship` through `landSession`, opening the landing screen at a blocking step and printing the finishing command without a terminal. Update `docs/reference/config.md` and the landing section of `docs/concepts/orchestrated-runs.md`, add **Ship recipe** to `GLOSSARY.md`, and amend the Overview diagram in `ARCHITECTURE.md` so land and publish read as one ship step.

- Replaced `implement.final.land` with `implement.final.ship`, an ordered recipe validated in config: `ask` alone,
  `sign` first, `push` after `merge`, and at most one of `merge`, `checkout`, or `pr`. The old `land` config key is
  rejected with a message naming `final.ship`.
- Saved runs keep the recipe in `RunSettings.Ship`. A run saved with only `land` maps to a one-step recipe, and `none`
  maps to an empty one.
- `cli.ship` replaces `cli.applyLand`. It replays the branch, runs recipe steps through `landSession`, opens the landing
  screen at the first blocking step with that action preselected, and without a terminal stops, keeps the branch, and
  prints the commands that finish the recipe.
- `--print` now shows `ship <steps>`, and the landing screen accepts a preselected action.
- Updated `docs/reference/config.md`, the shipping section of `docs/concepts/orchestrated-runs.md`,
  `docs/reference/commands.md`, **Ship recipe** in `GLOSSARY.md`, and the Overview diagram in `ARCHITECTURE.md`.

### Task 2: Add `BuiltinCheck` to `implement.PreCheckOptions` and the recipe checks: the signing probe, provider readiness with remote and base, and the base branch and upstream for `merge` and `push`. Document them in the readiness checks section of `docs/concepts/orchestrated-runs.md`.

- Added `implement.BuiltinCheck` and `PreCheckOptions.Builtin`; built-ins run after the configured checks and report in
  the same failure list.
- Added recipe checks in `internal/orchestrate/recipecheck.go`: a signing probe, provider/remote/base readiness for `pr`,
  the base branch for `merge`, and the base upstream for `push`. A resume reads the recipe the saved run carries.
- Added `gitx.Repo.SignProbe`, which signs a dangling commit on the empty tree, and `gitx.Repo.UpstreamOf`.
- `orchestrate.Options` now takes a `publish.Provider`, supplied by the CLI through `resolvePublishProvider`.
- Documented the checks in the readiness section of `docs/concepts/orchestrated-runs.md` and raised that doc's line
  budget.

### Phase 2: Base sync before the final gate

Tasks:

- [x] Add the `sync` gate stage with the clean path: `gitx.Fetch`, zdiff3 markers in `MergeTrees`, `Store.RebaseCheckpoints`, `Run.Sync`, and the moved `Run.Base`; update `docs/reference/run-state.md`.
- [x] Extract `integrateTree(scope)` from `integrateGroup`, add the prompt's sync block, and route a sync conflict through it with the fold into a `sync` checkpoint and the resolved files in the final verify summary. Amend the **Integration** term in `GLOSSARY.md` to cover base sync, add **Base sync**, and amend the Git and worktree safety section of `ARCHITECTURE.md`. Update the final gate and integration sections of `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 23m45s, $0.45, 30028877 input / 118936 output / 29599034 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the `sync` gate stage with the clean path: `gitx.Fetch`, zdiff3 markers in `MergeTrees`, `Store.RebaseCheckpoints`, `Run.Sync`, and the moved `Run.Base`; update `docs/reference/run-state.md`.

- Added `gitx.Fetch`, `gitx.CommitTree`, and `gitx.UpdateRef`, and made `MergeTrees` write zdiff3 conflict markers.
- Added the `sync` gate stage before `verify`, `GateStageSync`, and `Run.Sync`; `beginFinalGate` now saves `sync` and a
  resume re-enters it.
- Added `Store.RebaseCheckpoints`, which three-way merges every checkpoint tree onto the new base and writes new hidden
  refs; a real-commit run then replays the rebased checkpoints from the moved `Run.Base`.
- The sync target is the local base branch tip, or the fetched remote-tracking tip for a `pr` recipe. A failed fetch
  warns and keeps the local ref.
- Added tests for fetch, zdiff3 markers, checkpoint rebasing, a clean run sync, and the unchanged-base no-op, and
  documented the base, sync stage, and saved fields in `docs/reference/run-state.md`.

### Task 4: Extract `integrateTree(scope)` from `integrateGroup`, add the prompt's sync block, and route a sync conflict through it with the fold into a `sync` checkpoint and the resolved files in the final verify summary. Amend the **Integration** term in `GLOSSARY.md` to cover base sync, add **Base sync**, and amend the Git and worktree safety section of `ARCHITECTURE.md`. Update the final gate and integration sections of `docs/concepts/orchestrated-runs.md`.

- Moved the lane-free round out of `integrateGroup` into `integrateTree(scope)`; a lane landing and a base sync now share it.
- A sync conflict writes the conflicted tree, saves `Run.Sync.Problem`, and runs an integration round whose prompt names the base branch, the old and new tips, and the conflicted files.
- An approved round rebases the clean checkpoint prefix, folds the rest into one `sync` checkpoint, moves `Run.Base`, records `Run.Sync.Folded` and `Run.Sync.Resolved`, and replays a real-commit branch.
- The final reviewers' verify summary appends `; base sync resolved: <files>`.
- Amended the Integration term and added Base sync in `GLOSSARY.md`, the Git and worktree safety section in `ARCHITECTURE.md`, and the final gate and integration sections of `docs/concepts/orchestrated-runs.md`; corrected the sync table in `docs/reference/run-state.md`.

### Phase 3: Conflict forecast

Tasks:

- [x] Save `Run.Forecast` after each checkpoint with a name-only `MergeTrees` and show it in `status`, `watch`, the feed, and the Herdr panel's run card in the warning tone. Add **Conflict forecast** to `GLOSSARY.md` and update `docs/guides/herdr.md` and `docs/reference/run-state.md`.

Phase totals: 1 checkpoints, 7m32s, $0.18, 12941968 input / 40339 output / 12765628 cache read / 0 cache write tokens

Checkpoints: task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Save `Run.Forecast` after each checkpoint with a name-only `MergeTrees` and show it in `status`, `watch`, the feed, and the Herdr panel's run card in the warning tone. Add **Conflict forecast** to `GLOSSARY.md` and update `docs/guides/herdr.md` and `docs/reference/run-state.md`.

- Every checkpoint now saves `Run.Forecast{BaseTip, Conflicts, At}` by comparing the checkpoint tree with the base branch's local tip through `MergeTrees` in name-only mode. A tip the run base already contains skips the merge and saves a clean forecast.
- `status` and `watch` print `forecast: ⚠ conflicts with main in 2 files: a.go, b.go`; the feed carries `run.forecast` with a `summary`; the Herdr run card draws the same line in the warning tone.
- A base sync clears the saved forecast because the merge it ran resolved the warning.
- Added the Conflict forecast term to `GLOSSARY.md` and updated `docs/guides/herdr.md` and `docs/reference/run-state.md`.
- Tests cover a moved base that conflicts, a clean base, the view text, feed wire shape, panel card, and status/output.

### Phase 4: Re-sync at ship time and the ship summary

Tasks:

- [x] Add `orchestrate.Resync` as the `resync` gate stage (worktree from the branch, sync, integration round, final verify, materialize) and call it from `cli.ship` when the base moved, retrying once before falling back to the landing screen.
- [x] Add the ship section to `BuildReport` and `summary.md`, and print the run report once, after `ship`. Update the run summary section of `docs/concepts/orchestrated-runs.md`.

Phase totals: 3 checkpoints, 40m57s, $1.93, 40372934 input / 207016 output / 39685167 cache read / 131825 cache write tokens

Checkpoints: task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add `orchestrate.Resync` as the `resync` gate stage (worktree from the branch, sync, integration round, final verify, materialize) and call it from `cli.ship` when the base moved, retrying once before falling back to the landing screen.

- Added `orchestrate.Resync` and `GateStageResync`. It reopens the run worktree from its branch, runs the existing sync and integration round, runs the final verify without review, then replays and removes the worktree and marks the run done.
- `cli.ship` syncs a done run before the recipe when the base moved, retries the stage once, and falls back to the landing screen after a second move.
- A stopped resync keeps its stage. `complete` resumes it before the auto-close short circuit. An auto-closed run reads the design from the main tree and writes resync notes to the worktree run folder, so the resync snapshot does not re-add the change folder.
- `status`, `watch`, and the dashboard map `resync` to working; `docs/reference/run-state.md` names the stage.
- Tests cover a clean sync and verify, no base move, a conflict through an integration round, a verify failure and resume, an auto-closed conflict, and `ship` resyncing then fast-forwarding `main`.

### Task 7: Add the ship section to `BuildReport` and `summary.md`, and print the run report once, after `ship`. Update the run summary section of `docs/concepts/orchestrated-runs.md`.

- `orchestrate.Report` carries a `Ship` section built from `Run.Sync` and the new `Run.Ship`: the base sync tips with resolved and folded files, the branch's commit count and signature state, and the result (merged base tip, checkout or kept branch, pushed base). A PR-only recipe keeps using the existing `pr` row.
- `BuildSummary` renders the same ship section after the final gate. Before ship it names the sync and planned recipe; `cli.ship` records `Run.Ship`, saves it, and rewrites the run-folder summary with the concrete result.
- `cli.ship` tracks each step's outcome in `landSession` (signed, merged head and branch, checkout, push, kept) and records it for every ship path, including `ask` and the no-terminal fallback.
- `runOrchestrated` now prints the run report once, after `ship` returns, so a resync, a merge, and the summary path share one card.
- The run summary section of `docs/concepts/orchestrated-runs.md` names the Ship section and the report order.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/implement-sessions.md — still true: its Pre-checks section covers the configured `implement.pre_checks` commands of a plain implement session. Only orchestrated `Start` adds the new `Builtin` recipe checks, and orchestrated-runs.md and config.md document them. (claude@claude-opus-5-5)
- docs/concepts/living-docs.md — still true: the diff only renames the vocab test fixture key from `final.land` to `final.ship`, and the doc names neither key nor any behavior that changed. (claude@claude-opus-5-5)
- docs/guides/analyze-reviews.md — still true: the `finding_test.go` edit is a `strings.SplitSeq` tidying with no behavior change to analyze. (claude@claude-opus-5-5)
- docs/reference/doc-front-matter.md — still true: the names test fixture change does not touch front matter fields, doc types, or lint rules. (claude@claude-opus-5-5)
