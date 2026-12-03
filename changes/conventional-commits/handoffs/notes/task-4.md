## Done

- Added pure `ClassifyPaths` with docs, test, ci, and build classes, specificity from test to ci to build to docs, and leading-`./` cleanup.
- Added `gitx.ChangedPaths` on both `Repo` and `Worktree`, reading `diff-tree` with `--no-renames` and raw NUL paths.
- Added the `ChangedPaths` input to `CommitPlans` and classified every checkpoint against the tree before it, starting from `Run.Base`.
- Typed task, final-gate, and close commits by path first, then by note, while a note type of `revert` always wins.
- Wired the path reader from `Materialize` and passed `nil` from the ship commit count.

## Deviations

- `Materialize` cannot call a diff method on `Replayer`, so it type-asserts the replayer to a new `ChangeReader` interface. A replayer without `ChangedPaths` replays untyped, which keeps the old fake replayer working.
- `testdata`, `test`, and `tests` match a directory segment at any depth, not only the repository root, because Go projects keep `testdata` beside each package.
- `ChangedPaths` adds `-z` to the design's command so paths with spaces or non-ASCII names come back raw and unquoted.
- When a path type replaces the note's type, the note's scope and breaking marker stay on the header. The design names only the type, and the scope still describes the touched area.

## Open issues

- Any `.md` counts as docs, including a task note under `changes/`. A resumed task that changed only its note now commits as `docs: Second task`; the resume test asserts that new subject.
- A single unclassified path makes the whole commit untyped even when every other path shares a class. That is the design's "every path in one class" rule and leaves ordinary code commits to their notes.
- `ChangeReader` is exported only because `Materialize` uses it across the package boundary in its signature set; no callers need to name it.

## Next-phase notes

- Phase 2's aggregation can reuse the per-checkpoint path types that `classifyCheckpoints` already computes; expose or move that helper rather than repeating diffs.
- A close diff that is docs currently renders `docs: Close <slug> into ADR`. The next task's lowercase close default (`docs: close <slug> into ADR`) covers the no-path fallback.
- Path typing accepts worker scopes. Aggregation can compare parsed scopes directly and drop them when they differ.

## Commit

Type task commits from the paths they changed

Path classification types commits from a fact about the diff, while the note's type remains the fallback and revert keeps its intent. Typing task, final, and close commits now gives later phase and squash aggregation a typed constituent to build on.
