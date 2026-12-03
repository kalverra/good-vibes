---
id: adr-adr-area-folders
title: File ADRs in area folders
type: decision
summary: Add one ADR resolver that maps slugs to files by scanning the decisions tree, and route every command through it.
area: docs
touched:
    - .agents/skills/gv-areas
    - GLOSSARY.md
    - changes/conventional-commits
    - internal/change
    - internal/check
    - internal/cli
    - internal/closing
    - internal/config
    - internal/docs
    - internal/feed
    - internal/gitx
    - internal/implement
    - internal/markdown
    - internal/orchestrate
    - internal/templates/files/skills/areas
related:
    - agent-access
    - change-lifecycle
    - commands
    - config
    - doc-front-matter
    - git-hooks
    - glossary
    - herdr
    - implement-sessions
    - living-docs
    - markdown
    - orchestrated-runs
    - reorganize-adr-areas
    - run-state
replaces:
    - adr-decision-areas
closed: "2026-12-03"
---

# File ADRs in area folders

## Context

`decision-areas` grouped ADRs by an `area` field and generated one map per area, but kept the files in one flat folder.
It turned down folders because code finds an ADR by building its path, and because a wrong area would mean a file move
and broken links.

The flat folder now holds 129 ADRs, about four new ones a day. The generated maps serve agents well, but people browse
the file tree. On GitHub, a teammate opening `docs/decisions/` sees 129 files in one list, with replaced decisions mixed
in among live ones. That is one of the first things a new user sees in this repo, and in their own repo a few months in.

```mermaid
flowchart LR
  DONE[good-vibes done] -->|writes| FLAT["decisions/: 129 files, flat"]
  FLAT -->|generated| MAPS[area maps in decisions/areas]
  CODE[close, check, depends, pr-body, history lookup] -->|build decisions/slug.md| FLAT
  PERSON[person browsing GitHub] -->|scrolls| FLAT
```

## Goals and non-goals

**Why now:** the team release puts the decisions folder in front of new readers, and it grows every day.

**Success looks like:**

- `docs/decisions/` holds one folder per declared area, plus one for ADRs with no area. Inside each, live ADRs sit at
  the top and replaced ADRs sit in a `replaced/` folder.
- Code finds an ADR by its slug, never by building a path, so where the file sits does not matter to any command.
- `done` writes a new ADR into its area's folder. Replacing an ADR moves the old one into `replaced/`.
- Changing an ADR's area through the area commands moves the file and fixes links to it in one step.
- `check` fails when an ADR's folder does not match its `area` field, so the two never drift.
- The git-history lookup in `docs for <path>` still finds ADRs after they move.
- Repos that declare no areas keep the flat layout.
- One command migrates an existing flat folder, and this repo uses it.

**Non-goals:**

- Changing ADR ids, slugs, or content.
- Nested areas.
- Deleting replaced ADRs.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BC[commands] -->|build decisions/slug.md| BF[flat folder]
  end
  subgraph After
    AC[commands] -->|lookup by slug| AR[ADR resolver]:::new
    AR --> AF["decisions/area/slug.md<br/>decisions/area/replaced/slug.md"]:::new
    AA[area commands] -->|move file, fix links| AF
    CK[check] -->|folder matches area| AF
  end
  classDef new stroke-width:3px
```

Add one ADR resolver that maps slugs to files by scanning the decisions tree, and route every command through it. Lay
files out by area and replaced state. Make the binary the only thing that moves ADRs, and have `check` enforce that the
folder matches the field. History lookups follow renames.

This reverses one part of `decision-areas`: the field stays the source of truth, and the folder now follows it.

**Why this way.** It fixes both of `decision-areas`' objections instead of living with them: the resolver removes path
building, and binary-owned moves plus a `check` rule remove drift. Moving only replaced ADRs into one `replaced/` folder
was the cheaper option. It cuts some clutter but still leaves about a hundred live files in one list.

**Why `medium` complexity.** The resolver is simple, but every reader of the decisions folder must switch to it, and
area moves must rewrite links correctly.

**Why `medium` risk.** A missed path reader breaks close or dependency checks for moved ADRs, and history lookups can
silently lose results. Existing tests cover close and check, and a full-flow test on a migrated fixture covers the rest.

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

## Docs checked

- docs/concepts/implement-sessions.md — still true: it describes the dependency gate in prose and never names an ADR
  path; `UnmetDependencies` only swapped its resolver. (claude@claude-opus-5-5)
- docs/concepts/living-docs.md — still true: the map section describes `llms.txt` and `areas/<area>.txt`, which keep
  their place and format; it states nothing about where ADR files sit. (claude@claude-opus-5-5)
- docs/guides/agent-access.md — still true: it explains how `good-vibes guide areas` prints the embedded skill, and the
  skill's new content does not change that mechanism. (claude@claude-opus-5-5)
- docs/guides/git-hooks.md — still true: the hook and CI snippets run `good-vibes check` unchanged; the new rule runs
  inside it. (claude@claude-opus-5-5)
- docs/guides/herdr.md — still true: the feed's dependency states read the same; only the resolver behind them changed.
  (claude@claude-opus-5-5)
- docs/guides/markdown.md — still true: it covers the rumdl standard; `markdown.Links` is an internal parser with no
  user-facing rule. (claude@claude-opus-5-5)
- docs/reference/run-state.md — still true: it does not document `ADRPath` or its prediction, so the close overwriting
  it changes nothing it states. (claude@claude-opus-5-5)
