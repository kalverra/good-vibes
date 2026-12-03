# Phase 2: Phase 2: Type commits from their diff and their tasks

## Done

### Task 4: Add `ClassifyPaths`, `gitx.ChangedPaths` on `Repo` and `Worktree`, and the `ChangedPaths` input to `CommitPlans`, wired from `Materialize` and passed nil from the ship commit count; type task, close, and final commits by path, then by note, with `revert` kept from the note.

- Added pure `ClassifyPaths` with docs, test, ci, and build classes, specificity from test to ci to build to docs, and leading-`./` cleanup.
- Added `gitx.ChangedPaths` on both `Repo` and `Worktree`, reading `diff-tree` with `--no-renames` and raw NUL paths.
- Added the `ChangedPaths` input to `CommitPlans` and classified every checkpoint against the tree before it, starting from `Run.Base`.
- Typed task, final-gate, and close commits by path first, then by note, while a note type of `revert` always wins.
- Wired the path reader from `Materialize` and passed `nil` from the ship commit count.

### Task 5: Aggregate phase and squash types when every constituent is typed, keeping a shared scope and any breaking flag, and change the close default subject to `docs: close <slug> into ADR`. Update the commit section of `docs/concepts/orchestrated-runs.md`.

- Aggregated each phase commit's type from every constituent's effective header, taking the most significant type,
  keeping a scope only when all constituents share it, and marking breaking when any does.
- Aggregated the squash commit from its tasks and final gate while leaving out the close checkpoint, which is always
  docs.
- Changed the close fallback subject to `docs: close <slug> into ADR`.
- Documented path-first typing, phase and squash aggregation, and the new close default in the commit section of
  `docs/concepts/orchestrated-runs.md`.

## Deviations

### Task 4

- `Materialize` cannot call a diff method on `Replayer`, so it type-asserts the replayer to a new `ChangeReader` interface. A replayer without `ChangedPaths` replays untyped, which keeps the old fake replayer working.
- `testdata`, `test`, and `tests` match a directory segment at any depth, not only the repository root, because Go projects keep `testdata` beside each package.
- `ChangedPaths` adds `-z` to the design's command so paths with spaces or non-ASCII names come back raw and unquoted.
- When a path type replaces the note's type, the note's scope and breaking marker stay on the header. The design names only the type, and the scope still describes the touched area.

### Task 5

- Aggregation also treats a constituent's `BREAKING CHANGE:` footer as breaking even when its subject has no `!`. The
  design says breaking follows the constituent flags, but the footer is the fact that sets `!` on that constituent's own
  commit, so the aggregate sees it too.
- `squashPlans` now receives the path types alongside the phase planner, so the squash aggregate sees path-typed tasks
  and final gate fixes as the design's single `CommitPlans(run, per, changed)` signature implies.

## Open issues

### Task 4

- Any `.md` counts as docs, including a task note under `changes/`. A resumed task that changed only its note now commits as `docs: Second task`; the resume test asserts that new subject.
- A single unclassified path makes the whole commit untyped even when every other path shares a class. That is the design's "every path in one class" rule and leaves ordinary code commits to their notes.
- `ChangeReader` is exported only because `Materialize` uses it across the package boundary in its signature set; no callers need to name it.

### Task 5

- Phase aggregation uses each task's own path type, not the phase commit's whole diff. A phase whose tasks are all docs
  stays docs even when the phase tree also moves code through a checkpoint the classifier could not type; that is what
  aggregating constituents means, but it is not the same as classifying the phase diff.

## Next-phase notes

### Task 4

- Phase 2's aggregation can reuse the per-checkpoint path types that `classifyCheckpoints` already computes; expose or move that helper rather than repeating diffs.
- A close diff that is docs currently renders `docs: Close <slug> into ADR`. The next task's lowercase close default (`docs: close <slug> into ADR`) covers the no-path fallback.
- Path typing accepts worker scopes. Aggregation can compare parsed scopes directly and drop them when they differ.

### Task 5

- Phase 3's `RunHeader(run, changed)` can call `classifyCheckpoints(run, changed)`, then `effectiveHeaders` and
  `aggregateHeader` over the same close-excluded list. Both helpers are unexported in `commit.go`.
- `aggregateHeader` takes a breaking flag separately from the headers, so callers pass whether `liftBreakingChanges`
  found any footer.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/cli/cli_test.go`
- `internal/gitx/commit.go`
- `internal/gitx/worktree.go`
- `internal/gitx/worktree_test.go`
- `internal/orchestrate/commit.go`
- `internal/orchestrate/commit_test.go`
- `internal/orchestrate/materialize.go`
- `internal/orchestrate/materialize_resume_test.go`
- `internal/orchestrate/materialize_test.go`
- `internal/orchestrate/paths.go`
- `internal/orchestrate/paths_test.go`
- `internal/orchestrate/run_test.go`
- `internal/ship/session.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix 600ms, lint 4s, markdown 0s, test 1m58.6s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
