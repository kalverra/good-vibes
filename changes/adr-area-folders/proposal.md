---
slug: adr-area-folders
status: implementing
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
amends: [glossary]
area: docs
replaces:
    - decision-areas
complexity: medium
risk: medium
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
