# Task 1

## Done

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

## Deviations

- The markdown gate failed on broken links and a duplicate heading that predate this task: `commit-provenance`'s change
  folder is gone, but two docs still linked to it. Fixed those links and the duplicate heading so `rumdl check .`
  passes.

## Open issues

- `Place` is flat-only as this task asks. Phase 2 changes its signature to `Place(slug, area, replaced)` and gives it
  the area layout.
- `change.Layout` still holds `DecisionsDir`; `recordPaths` builds a throwaway `docs.Decisions{Root: ...}` from it. Task 2
  replaces that field with a `docs.Decisions`.

## Next-phase notes

- `FindIn` expects both `Root` and the listing in the same form: project-relative slash paths. `git ls-tree -r --name-only`
  output passes straight in.
- Use `docs.DecisionsFor` as the only constructor so the trial-mode root redirect stays in one place.

## Commit

Add docs.Decisions resolver for ADR paths

Centralize how a slug maps to its ADR file so later phases can file ADRs in area folders without every caller
rebuilding `root/slug.md`. Find fails when a slug has two paths, so a half-finished move is visible instead of hidden.
