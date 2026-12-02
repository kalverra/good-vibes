# Task 2

## Done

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

## Deviations

- `snapshotRunMetadata` already called `docs.DecisionsFor` and `Place` after task 1, because removing `ADRFile` forced it
  there. Task 2 leaves that prediction alone and relies on `autoClose` to correct it with the path the close wrote.
- `cli/publish` needed no direct edit: it calls the shared `recordLayout` and `change.ReadRecord`, so it picked up the
  resolver through them.
- `git ls-tree` pathspecs are relative to the project directory, so `RevFiles.List` uses `--full-name` and trims the
  project prefix. The task-1 note's claim that plain `git ls-tree -r --name-only` output passes straight in holds only at
  a repo root.

## Open issues

- `Place` is still flat-only. Phase 2 changes its signature to `Place(slug, area, replaced)` and gives it the area
  layout; until then `snapshotRunMetadata` predicts `root/slug.md` and `autoClose` overwrites it.
- `recordPaths` resolves the working tree through `List` plus `FindIn` rather than `Decisions.Find`. `FindIn`'s root
  filter supplies the hidden-folder and `areas/` skips, so any future change to `List` filtering must not drop `.md`
  files before `FindIn` sees them.

## Next-phase notes

- The next task changes `gitx.decisionCommits`; nothing in this task touched history lookup.
- `List` returns every file under the folder, not just ADRs. The resolver filters by base name and root, so passing a
  broad listing is safe and avoids a second walk.
- Contract tests can use `MemSource.List` to mimic a revision without a repo, but `RevFiles.List` matters for subfolder
  projects because that is where the pathspec form differs.

## Commit

Resolve ADRs through source listings

Read an ADR from wherever it sits in the working tree or at a git revision, so later area folders need no separate path
builder. The run now records the path the close actually wrote for its commit trailers.
