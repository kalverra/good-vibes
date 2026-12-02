# Close-out

## Overview

The flat decisions folder became an area tree, and every reader now finds an ADR by slug through one resolver. One
mover, `docs.Relocate`, does every file move and link rewrite. A lint rule keeps folders and `area` fields in step.

```mermaid
flowchart LR
  subgraph Before
    B0["commands"] -->|build decisions/slug.md| B1[["decisions/: 129 flat ADRs"]]
  end
  subgraph After
    C["close, check, depends, pr-body, docs for"] -->|look up by slug| R["docs.Decisions<br/>Find · FindIn · Place"]
    R --> L["decisions/&lt;area&gt;/&lt;slug&gt;.md"]
    R --> P["decisions/&lt;area&gt;/replaced/&lt;slug&gt;.md"]
    R --> U["decisions/unsorted/&lt;slug&gt;.md"]
    M["docs.Relocate<br/>sync · set · rename · close"] --> L
    M --> P
    K["check: adr-folder"] -.->|folder must match area| L
    H["docs for --git"] -.->|skips pure renames| L
  end
```

A repo that declares no areas keeps the flat layout. This repo migrated all 129 ADRs into nine area folders, with two
replaced Herdr ADRs under `herdr/replaced/`, in one commit.

## Consequences

- **Easier:** a person browsing `docs/decisions/` sees one folder per area, live ADRs at the top, and replaced ADRs
  separated, instead of 129 files in one list.
- **Easier:** no command builds an ADR path. Removing `change.ADRPath` and `change.ADRFile` turned every missed builder
  into a compile error, and `DecisionsFor` is the only config reader, so trial mode meets the change at one function.
- **Easier:** changing an ADR's area, or closing a change that replaces one, moves the file and rewrites relative links
  in the same step. `check` then fails if a folder and its `area` field disagree.
- **Easier:** `docs area sync` migrates a flat folder, repairs a hand move, and finishes a partial move. A second run is
  a no-op.
- **Easier:** `docs for <path> --git` survives a move. The history walk skips pure renames and still keys ADRs by base
  name, so a move commit does not tie every ADR to its own diff.
- **Harder:** moving files made link rewriting part of the ADR lifecycle. A bad rewrite can break links across living
  docs; the rewrite is limited to links that resolve to a moved file or sit inside one, and it lands in one reviewable
  commit.
- **Harder:** ADR depth now varies, so new code that hand-builds a path breaks on nested ADRs. The resolver is the fix,
  but nothing stops a new caller from rebuilding `root/slug.md`.
- **Harder:** in a repo with declared areas, a flat ADR reports at the existing level, not as an error, until someone
  runs `docs area sync`. The guard is softer before migration than after.
- **Revisit:** whether the generated area maps should move next to their area folders, which would change the map
  contract agents read.
- **Revisit:** the 90% similarity floor that decides whether a rename counts as a move or an edit.
- **Revisit:** whether a hand-moved ADR at the decisions root should error after migration; today it only warns.

## Alternatives considered

- **One `replaced/` folder at the decisions root.** Cheaper, and it separates superseded decisions, but about a hundred
  live ADRs still sit in one list. It misses the browsing goal that drove the change.
- **Teach `change.ADRPath` about areas.** Callers such as `change.Dependencies` know only a slug, so each would have to
  parse front matter. A walk by base name is cheaper and needs no area.
- **A generated slug-to-path index.** One more file to drift, and the tree already is the index. `Find` also turns a
  slug in two places into a loud error, which an index would hide.
- **`git mv` for moves.** It needs a repo and a clean index, and fails in a plain folder or inside a run worktree. A
  plain rename plus similarity detection works everywhere and leaves git to notice the move.
- **Drop every rename entry from history.** Simpler than a similarity floor, but it loses a commit that both moved and
  edited an ADR. Keeping low-similarity renames at both ends preserves those edits.
- **Make `adr-folder` an unconditional error.** It would have failed `docs lint` on all 129 flat ADRs before the
  migration. The rule reports a flat ADR at the existing level and still errors on a wrong area folder.
- **Have `Relocate` return link spans.** The command could then count links, but paths are what a person can act on, so
  it reports "rewrote M files" with the file list.
- **A transactional move.** `PlanMoves` and `Relocate` write first and remove after. Close already rolls the worktree
  back on failure; sync leaves a duplicate that `Find` reports, and a rerun finishes it.

## Implementation notes

- Phase 1 shipped a flat-only `Place` and phase 2 changed its signature to `Place(slug, area, replaced)`. Any code that
  builds a `docs.Decisions` without `DecisionsFor` must carry the declared `Areas` as well as `Root`, or `Place` quietly
  returns the flat layout.
- `snapshotRunMetadata` predicts an ADR path before close, and it can be wrong for an area or a `replaces` move.
  `autoClose` overwrites `run.ADRPath` with the path the close wrote, so trailers and PR bodies name the real file.
- `git ls-tree` pathspecs are relative to the project directory, so `RevFiles.List` uses `--full-name` and trims the
  project prefix. The design's claim that plain `ls-tree` output drops straight into `FindIn` holds only at a repo root.
- The design said `PlanMoves` drops a stale duplicate whose bytes match the placed copy. It actually keeps the stale
  path as the move source and writes the rewritten body over the placed copy, which clears the duplicate even when the
  move rewrote links. A placed copy with a real edit is skipped, so sync never clobbers it; `id` lint names both paths
  for a person to settle.
- `markdown.Links` reads inline links and reference definitions only. Autolinks, bare URLs, and path mentions in prose
  or code spans stay as written, so a moved ADR can still mention an old path in text by design.
- The `adr-folder` rule takes `LintOptions.Decisions`. A zero value turns it off, so a new lint entry point must set it
  or the rule silently disappears.
- `closing.Result.Moved` holds destination paths only. The sources stay inside the close plan.
- The 90% floor lives in `pureRenameScore` in `internal/gitx/history.go`. A move that rewrites links in a very short ADR
  can fall below it and tie the slug to the move commit. A rename that git fails to detect appears as a delete plus an
  add, and both base names count.
- `docs area sync` flattens nested ADRs back to the root when a repo removes all declared areas. That is the repair path
  for a config change, not a bug.
- Every `Relocate` caller must pass the same source set through `Scan.RelocateSources`. A new caller that passes less
  leaves links outside its sources pointing at the old path.

## Follow-ups

- Decide whether `README.md` and `docs/guides/getting-started.md` should show an area path, or say they assume a repo
  with no declared areas. Both still show `docs/decisions/rate-limit-api.md`, which is correct only for a flat repo.
- Check the Hugo site starter by eye: nested decision sections may list area folders in the sidebar. Either adjust the
  starter or add a render check so the layout stays readable.
- Decide whether `docs/decisions/areas/<area>.txt` maps should move inside each area folder. It reads better, but it
  changes the map contract agents rely on, so it needs its own proposal.
- Make a hand-moved ADR at the decisions root an error after migration, or document the warning as permanent. Today the
  root is always read as the pre-migration state.
- Raise or replace the 90% similarity floor if a short ADR with a rewritten link ties its slug to a move commit, and add
  a fixture test with a small ADR to pin the behavior.
- Make `adr-folder` fail closed when `LintOptions.Decisions` is zero, or give every lint entry point a constructor that
  sets it. A zero value should not be able to hide the rule.
- Replace `recordPaths`' working-tree `List` plus `FindIn` with `Decisions.Find`, or add a test that `List` keeps `.md`
  files, so a future filter change cannot hide a nested ADR from `pr-body`.
- Widen `closing.Result.Moved` to carry sources and destinations if a caller needs both, such as a future undo command.
