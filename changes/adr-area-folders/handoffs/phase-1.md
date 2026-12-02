# Phase 1: Phase 1: Find ADRs through one resolver

## Done

### Task 1: Add `docs.Decisions` with `DecisionsFor`, `Find`, `FindIn`, and a flat-only `Place`. Remove `change.ADRPath` and `change.ADRFile`, and switch `closing.Prepare`, `change.Dependencies` (`resolve`, `Problems`), and every `NewDependencies` caller (`check`, `cli/check`, `cli/change_cmds`, `feed`, `implement`) to it, with tests for nested and duplicate ADRs.

- Added `docs.Decisions` with `DecisionsFor`, `Find`, `FindIn`, and a flat-only `Place` in
  `internal/docs/decisions.go`.
- `Find` and `FindIn` walk all depths, skip hidden folders and the `areas/` map folder, and error when one slug has two
  paths.
- Removed `change.ADRPath` and `change.ADRFile`; `change.Dependencies` and every `NewDependencies` caller now take a
  `docs.Decisions`.
- `closing.Prepare` places its ADR through the resolver, and `recordPaths`/`snapshotRunMetadata` call `Place` so the
  removed helpers have no leftover callers.
- Added resolver tests for flat, nested, replaced, duplicate, and map-folder ADRs, plus dependency tests for a nested
  `depends_on`/`replaces` and duplicate detection.
- Repaired the markdown gate's stale links in `changes/conventional-commits/proposal.md` and
  `docs/decisions/commit-provenance.md`, and renamed that ADR's proposal-side alternatives heading so it no longer
  repeats the close-out heading.

### Task 2: Give `change.FileSource` a `List`, implement it on `DirSource` and `gitx.RevFiles` (`git ls-tree`), make `change.Layout` carry `docs.Decisions`, and resolve the ADR in `ReadRecord` and `recordPaths`. Switch `cli/prbody`, `cli/publish`, and `orchestrate.snapshotRunMetadata` to it, and have `autoClose` store the path the close wrote.

- `change.FileSource` gained `List(dirRel string) ([]string, error)`. `DirSource` walks the working tree, `MemSource`
  filters its keys, and `gitx.RevFiles` runs `git ls-tree -r --name-only --full-name <rev> -- <dir>`.
- `change.Layout` now carries a `docs.Decisions` instead of `DecisionsDir`. `ReadRecord` and `recordPaths` resolve an
  existing ADR through `FindIn`, so links point at a nested path, and fall back to `Place` when the ADR does not exist.
- `cli/prbody`'s `recordLayout` builds a project-relative `docs.Decisions`; `pr-body` and `publish` now read a nested ADR
  from both the working tree and a git revision.
- `autoClose` stores the path the close actually wrote on `run.ADRPath` after its checkpoint succeeds, so later commit
  trailers and PR bodies name the real ADR.
- Added tests for recursive listings, nested and duplicate ADR records, revision listings inside a project subfolder, and
  the auto-close run path.

### Task 3: Make `gitx.decisionCommits` read `--name-status -M`, drop rename-only entries, and keep the base-name slug, so `docs for --git` finds an ADR after it moves and does not tie every ADR to a move commit. Fixture-repo test for both.

- `gitx.decisionCommits` now reads `git log --name-status -M`, so it sees each path's status instead of a bare name.
- Rename entries at or above 90% similarity are dropped, which covers an `R100` move and a move that only rewrites
  relative links. A code path changed alongside a `docs area sync` commit no longer picks up every ADR.
- Lower-similarity renames keep both ends, so a move that really edits an ADR still ties the slug to the commit. Copies
  keep only their destination.
- Slugs still come from `path.Base`, so an ADR edited at a nested path after a move resolves to the same slug.
- Added a fixture-repo test: code that landed with an ADR keeps it, a move commit's unrelated code gets nothing, and a
  later edit at the new area folder finds the base-name slug.

## Deviations

### Task 1

- The markdown gate failed on broken links and a duplicate heading that predate this task: `commit-provenance`'s change
  folder is gone, but two docs still linked to it. Fixed those links and the duplicate heading so `rumdl check .`
  passes.

### Task 2

- `snapshotRunMetadata` already called `docs.DecisionsFor` and `Place` after task 1, because removing `ADRFile` forced it
  there. Task 2 leaves that prediction alone and relies on `autoClose` to correct it with the path the close wrote.
- `cli/publish` needed no direct edit: it calls the shared `recordLayout` and `change.ReadRecord`, so it picked up the
  resolver through them.
- `git ls-tree` pathspecs are relative to the project directory, so `RevFiles.List` uses `--full-name` and trims the
  project prefix. The task-1 note's claim that plain `git ls-tree -r --name-only` output passes straight in holds only at
  a repo root.

## Open issues

### Task 1

- `Place` is flat-only as this task asks. Phase 2 changes its signature to `Place(slug, area, replaced)` and gives it
  the area layout.
- `change.Layout` still holds `DecisionsDir`; `recordPaths` builds a throwaway `docs.Decisions{Root: ...}` from it. Task 2
  replaces that field with a `docs.Decisions`.

### Task 2

- `Place` is still flat-only. Phase 2 changes its signature to `Place(slug, area, replaced)` and gives it the area
  layout; until then `snapshotRunMetadata` predicts `root/slug.md` and `autoClose` overwrites it.
- `recordPaths` resolves the working tree through `List` plus `FindIn` rather than `Decisions.Find`. `FindIn`'s root
  filter supplies the hidden-folder and `areas/` skips, so any future change to `List` filtering must not drop `.md`
  files before `FindIn` sees them.

### Task 3

- The 90% floor is a heuristic. A move that rewrites links in a very short ADR can fall below it and count as an edit,
  tying that slug to the move commit. Raise or replace the threshold if that shows up in practice.
- Renames below the git detection floor appear as a delete plus an add. Both base names count, which matches the old
  behavior but can briefly tie an old slug to a commit that did not touch it.

## Next-phase notes

### Task 1

- `FindIn` expects both `Root` and the listing in the same form: project-relative slash paths. `git ls-tree -r --name-only`
  output passes straight in.
- Use `docs.DecisionsFor` as the only constructor so the trial-mode root redirect stays in one place.

### Task 2

- The next task changes `gitx.decisionCommits`; nothing in this task touched history lookup.
- `List` returns every file under the folder, not just ADRs. The resolver filters by base name and root, so passing a
  broad listing is safe and avoids a second walk.
- Contract tests can use `MemSource.List` to mimic a revision without a repo, but `RevFiles.List` matters for subfolder
  projects because that is where the pathspec form differs.

### Task 3

- `DecisionSlugsForPaths` is unchanged. Only `decisionCommits` changed, so trailers, subjects, and the 200-commit scan
  behave as before.
- The fixture test uses `docs/decisions/{docs,unsorted}/<slug>.md`, which matches the area layout `Place` will write in
  phase 2.
- Any future change to the similarity floor lives in `pureRenameScore` in `internal/gitx/history.go`.

## Files touched

- `changes/conventional-commits/proposal.md`
- `docs/decisions/commit-provenance.md`
- `docs/decisions/harness-folder-access.md`
- `internal/change/change.go`
- `internal/change/change_test.go`
- `internal/change/depends.go`
- `internal/change/depends_test.go`
- `internal/change/prbody_test.go`
- `internal/change/record.go`
- `internal/change/record_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/check.go`
- `internal/cli/prbody.go`
- `internal/cli/publish_internal_test.go`
- `internal/closing/prepare.go`
- `internal/docs/decisions.go`
- `internal/docs/decisions_test.go`
- `internal/feed/feed.go`
- `internal/gitx/gitx.go`
- `internal/gitx/gitx_test.go`
- `internal/gitx/history.go`
- `internal/gitx/history_test.go`
- `internal/implement/depends.go`
- `internal/orchestrate/autoclose.go`
- `internal/orchestrate/autoclose_test.go`
- `internal/orchestrate/run.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: lint 8.9s, test 1m13.8s, tidy 0s; skipped: markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 1
