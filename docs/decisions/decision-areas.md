---
id: adr-decision-areas
title: Group ADRs into areas with a bounded map
type: decision
summary: Give each ADR one **area**, a topic from a short list the project declares in config (for example `herdr`, `tui`, `runs`, `docs`, `changes`).
area: docs
closed: 2026-11-25
touched:
    - .agents/skills/gv-areas
    - .agents/skills/gv-close
    - .agents/skills/gv-propose
    - GLOSSARY.md
    - changes/adr-front-matter
    - changes/design-accept
    - changes/land-batch
    - changes/review-and-security-docs
    - changes/review-prs
    - changes/shared-check-slots
    - changes/stacked-runs
    - good-vibes.toml
    - internal/change
    - internal/check
    - internal/cli
    - internal/closing
    - internal/config
    - internal/docs
    - internal/docs/testdata
    - internal/templates
    - internal/templates/files
    - internal/templates/files/skills/areas
    - internal/templates/files/skills/close
    - internal/templates/files/skills/propose
    - tools/docgen
related:
    - agent-access
    - change-files
    - change-lifecycle
    - commands
    - config
    - doc-front-matter
    - git-hooks
    - glossary
    - living-docs
    - reorganize-adr-areas
---

# Group ADRs into areas with a bounded map

## Context

Every closed change leaves one ADR in one flat folder. The folder has 118 ADRs after four weeks, about four a day, and
the pace is rising. At that rate it holds well over a thousand within a year.

The pain is the same for people and for agents:

- **A person sees a wall of files.** There is no grouping. The 13 `herdr-*` ADRs and the 7 `run-*` ADRs sit among
  unrelated ones, and the only order is the alphabet.
- **An agent's map grows with every ADR.** `docs/decisions/llms.txt` lists every ADR in one flat list. It is 123 lines
  and 20 KB today and grows in a straight line. An agent that reads it to find the ADR on a topic pays for all of them.
- **Nothing says what is still true.** A later ADR often replaces an earlier one (`complexity-risk-ratings` replaced
  `effort-ratings`; `herdr-panel` became `herdr-panel-redesign`, then `herdr-panel-consolidate`). The map lists both as
  equals. About 14 ADRs mention replacing or superseding another, but only in prose.
- **No ADR carries a topic.** None sets `tags`, and only 22 set `related`. The one structured hint, `touched`, lists
  code paths, and it is a poor topic key: `cli` and `orchestrate` each appear in about a sixth of the ADRs.

`docs for <path>` already finds ADRs from code, so an agent that starts from a file is served. The gap is the agent or
person who starts from a topic ("what did we decide about the Herdr panel?"), and the folder's growth.

```mermaid
flowchart LR
  CLOSE[good-vibes done] -->|writes| FLAT["decisions/ : 118 files, flat"]
  FLAT -->|lists all| MAP["decisions/llms.txt: 20 KB, grows per ADR"]
  MAP --> READER[agent or person]
  FLAT -.->|browse by name only| READER
  DOCSFOR["docs for path"] -->|git history + touched| FLAT
```

## Goals and non-goals

Goals:

- The map a reader opens first stays small as ADRs pile up. Its size follows the number of areas, not the number of
  ADRs.
- A reader can find the ADRs on a topic in two steps: pick an area, then read that area's list.
- A reader can tell a live decision from a replaced one without opening files.
- The grouping costs nothing at close time beyond one field the proposal already carries, and the binary checks it.
- Reorganizing is one repeatable flow. The first backfill of ADRs with no area, a rename, a merge, a split, and a
  rethink after the project changes all use the same steps and the same tools.

Non-goals:

- No change to `docs for`, ADR ids, or ADR bodies. A path or slug that works today keeps working.
- No summarising or merging of old ADRs into digests. That is a different problem (lossy, needs an agent) and can come
  later on top of this.
- No grouping of the living docs. They are few and already sorted by type.
- No deletion of replaced ADRs. They stay as history.
- No automatic recategorizing. An agent proposes an area list and an assignment, a person approves the list, and code
  applies it. No LLM runs when the map is generated, so the map never changes between runs.
- No compatibility mode. A repo with no area list behaves as it does today, and a repo with one is held to it.

## Decision

Give each ADR one **area**, a topic from a short list the project declares in config (for example `herdr`, `tui`,
`runs`, `docs`, `changes`). A proposal names its area, and `good-vibes done` copies it into the ADR. A proposal can also
say which earlier ADRs it replaces; the close records that on the new ADR. The binary then generates a two-level map
from those two fields.

```mermaid
flowchart LR
  CLOSE[good-vibes done] -->|writes| FLAT["decisions/ : flat, unchanged"]
  FLAT -->|lists all| MAP["decisions/llms.txt: 20 KB, grows per ADR"]
  MAP --> READER[agent or person]
```

```mermaid
flowchart LR
  PROP["proposal: area, replaces"] -->|good-vibes done| FLAT["decisions/ : flat, unchanged"]
  CFG["config: declared areas"] -.->|check: area must be declared| PROP
  FLAT -->|generated| TOP["decisions/llms.txt: one line per area, NEW"]
  TOP --> AREA["per-area list: live ADRs first, replaced ones after, NEW"]
  AREA --> READER[agent or person]
```

Files stay flat. The area is a field, not a folder, so a slug keeps one path and one id, and a wrong area is fixed by
editing one line, not by moving a file and every link to it. This is the main reason it beats the obvious alternatives:

- **Folders per area.** Best for browsing a file tree, but a slug's path is how close, check, dependency lookup,
  landing, and the git-history lookup find an ADR, so a move touches all of them. Areas also drift (a Herdr ADR that is
  really about runs), and a drifting folder means a file move and broken links.
- **Folders per month.** Needs no judgment and never overflows, but groups by when, not by what. It fixes the folder's
  size and none of the discovery problem.
- **Derive the area from `touched`.** Fully automatic, but the paths are too coarse (see Context) and an ADR often spans
  two.
- **Free-form `tags`.** Already exists, but unchecked tags drift into near-duplicates, and a map cannot be bounded by a
  list nobody curates. A declared, checked list can.

Replaced-by lives on the new ADR, not the old one, because an ADR is history and a change never edits one.

Declaring areas is what turns the rule on. A repo with no area list behaves as it does today. Once a repo declares one,
lint fails on any ADR without an area, or with an area that is not declared.

That one failure drives every reorganization, including the first. An ADR with no area and an ADR whose area was just
removed from the list are the same problem: it needs an area. So the work is one flow, run by a skill with small
deterministic tools. A status command lists what is unsorted, undeclared, or oversize. An agent reads it and proposes a
new list and an assignment. A person approves the list. Two commands, `set` and `rename`, apply the assignment by
rewriting one front matter line per ADR. Lint warns when an area grows past a cap, which is the cue to split it. The
first backfill of this repo is this flow run on a repo where every ADR is unsorted, and so is the rethink after a
fundamental shift in a project. Only the proposal's author picks an area for a new ADR, from the declared list, and
`propose` prints that list.

Rewriting the area on an old ADR is the single exception to "a change never edits an ADR", since it records a topic and
changes no decision. Rolling it out needs the binary first, because front matter keys are strict and an older binary
rejects `area`.

`complexity` is `medium`. The work crosses config, the proposal scaffold, the close step, the docs index generator,
lint, the area commands, and a skill, and the worker must keep the close recipe and the map output consistent, but
nothing in it needs deep reasoning. `risk` is `medium`. The close step runs at the end of every orchestrated run, so a
mistake there stops runs from closing, and the area commands rewrite many ADRs at once. Unit tests cover the generator,
the checks, and the commands well, and git reverts a bad rewrite; the part tests cover least is how the new map reads to
an agent.

The glossary amends the **ADR map** entry, which today says one file lists every ADR, and adds the **Area** term.

## Overview

ADRs stay flat files, but each now declares an `area`, and the generated map has two levels. This repo's 119 ADRs are
assigned to nine areas, and `docs/decisions/llms.txt` is 15 lines.

```mermaid
flowchart LR
  subgraph before["Before"]
    B1["proposal"] --> B2["ADR in a flat decisions folder"]
    B2 --> B3["llms.txt: every ADR, grows per ADR"]
  end
  subgraph after["After"]
    C1["config: docs.areas.NAME.summary"] -.->|"declares"| C2["proposal: area, replaces"]
    C2 -->|"done"| C3["ADR: area, replaces"]
    C3 --> C4["llms.txt: one line per area"]
    C4 --> C5["decisions/areas/NAME.txt: live, then replaced"]
    C6["docs area: status, set, rename"] --> C3
    C7["lint: area, replaces, area-size"] -.-> C3
  end
  B3 -.->|"replaced by"| C4
```

## Consequences

- **Easier:** the first map a reader opens is bounded by the area count, not the ADR count: nine areas and 15 lines over
  119 ADRs.
- **Easier:** topic discovery takes two steps: the top map, then one area map, with ADRs sorted by id inside it.
- **Easier:** a reader can tell live from replaced without opening files. Both levels of the map mark replaced ADRs and
  name the replacement, and `docs for` shows the same in text and JSON.
- **Easier:** close carries the proposal's `area` and `replaces` into the ADR, and rejects a missing or undeclared area
  before it writes, so a close cannot leave an ADR that fails `docs lint`.
- **Easier:** one flow handles the first backfill, a rename, a merge, a split, and a later rethink: `docs area`, a
  config edit, `set` or `rename`, `docs index`, `docs lint`, with the `areas` skill walking it.
- **Easier:** removing or renaming an area leaves no stale map. `docs index` deletes orphan area maps and the docs check
  reports them first.
- **Harder:** once a repo declares areas, every ADR and every open proposal needs one. A close without one fails, and
  `--force` is the only skip.
- **Harder:** the declared list in config and the `area` values on ADRs are two places that must agree. Only the ADR
  side has a command; config is edited by hand.
- **Harder:** an older binary rejects the new keys, so a checkout needs a binary at least as new as its docs.
- **Harder:** a bulk move is not a transaction. `set` and `rename` validate and read every target before writing, but an
  I/O failure partway through leaves the earlier files changed.
- **Revisit:** the size cap counts live ADRs only, so an area can hold unlimited replaced history without warning.
- **Revisit:** picking an area is still a judgment call. The skill and the person's approval carry it; nothing checks
  that an assignment is right.

## Alternatives considered

- **A folder per area.** The best browsing surface, but a slug's path is how close, check, dependency lookup, landing,
  and the git-history lookup find an ADR. A move touches all of them, and areas drift, so a drifting folder means a move
  and broken links. Areas as a field make a correction one line.
- **A folder per month.** Needs no judgment and never overflows, but it groups by when, not by what: it fixes the folder
  size and none of the discovery problem.
- **Derive the area from `touched`.** Fully automatic, but the paths are too coarse (`cli` and `orchestrate` each cover
  about a sixth of the ADRs), and many ADRs span two.
- **Free-form `tags`.** Already exists, but unchecked tags drift into near-duplicates, and a map cannot be bounded by a
  list nobody curates.
- **Store `replaced_by` on the old ADR.** That edits history, and two ADRs could disagree about each other. Pointing the
  new ADR at the old one also means an old ADR is never touched.
- **A date field to order ADRs.** Every ADR would need a backfill to fix an order ids already give.
- **One `areas.txt` with every ADR grouped under headings.** That is the flat map again: it still grows per ADR.
- **An alias table for renamed areas.** Old names would stay alive in every ADR forever; `rename` fixes the files in one
  step.

## Implementation notes

- The design said any `own_map` type gets area maps, but only decision docs can carry `area`, so area maps are
  decision-only and other own-map types keep their flat map.
- The design left several shapes open. Chosen: a top line such as
  `- [Herdr](areas/herdr.txt): summary. 11 live, 2 replaced.`, area maps split into `## Live` and `## Replaced`, an
  `OVER` column and `over_cap` JSON field for the cap, and the `area-size` lint rule with default 25.
- The design did not say what happens to an `area` value that is not a valid slug. The maps put those ADRs in `unsorted`
  so an arbitrary value cannot write outside `areas/`, while `docs area` lists the name as undeclared so its ids stay
  visible and `set` or `rename` can fix them. The two views can disagree about which bucket holds those ADRs.
- A declared area with no ADR gets no map and no top-map line, so a newly declared area stays invisible until something
  claims it.
- Two review findings are worth carrying forward. Close now rejects a declared-but-missing area, not just an empty one,
  because the first version could write an ADR that failed lint and then delete the change folder. And orphan map
  deletion and stale reporting share one helper, so the two paths cannot drift.
- `docs area set` and `rename` apply to ADRs only; a proposal's `area` and `replaces` have no CLI editor and are written
  by hand or by `propose --area` / `--replaces`. The checks and lint still catch a wrong value.
- `area-size` is always a warning, so `docs lint` exits zero on a cap finding alone. The cap ignores replaced ADRs.
- `docs for` text gained an `AREA` column, so a tool that parsed it by column position changes. JSON is the stable
  surface. No tool in this repo parsed the text.
- The installed binary had to be refreshed before the backfill; an older one fails on `area` in proposal front matter
  and on `docs.areas.*` in config.

## Follow-ups

- Finish the `replaces` backfill. `adr-complexity-risk-ratings` says it replaces `effort` but does not set
  `replaces: [adr-effort-ratings]`, and the `herdr-panel` → `herdr-panel-redesign` → `herdr-panel-consolidate` chain
  still shows every ADR as live. Add the missing `replaces` lines and rerun `docs index`.
- Reserve `unsorted` in config validation, or rename the bucket, so a project cannot declare an area that merges with
  the no-area bucket.
- Decide whether a declared area with no ADR should appear in the top map with a zero count, or whether `docs area` or
  lint should warn that a declared area is empty.
- Make `docs area` and the maps agree on undeclared names: today a valid-slug undeclared area gets its own map line with
  `(no summary)` and also appears under `undeclared`, while a non-slug value appears only under `undeclared` and lands
  in `unsorted`. Add a distinct invalid bucket, or report both views the same way.
- Add a command or `check --fix` path that sets a proposal's `area` and `replaces` after scaffolding, so an open
  proposal does not need a hand edit to pass `check`.
- Make the area map text a checked contract: add a doc section or a shape golden that other tools can rely on, rather
  than only the current golden files.
- If partial bulk writes matter, make `set` and `rename` roll back or resume: write all files to temporaries and rename
  them, or record the completed targets so a rerun finishes the move.

## Docs checked

- docs/concepts/change-lifecycle.md — updated
- docs/guides/git-hooks.md — still true: pre-commit still runs `check --fast` over proposals, and the new `area` and
  `replaces` findings are part of that proposal check. No claim in the guide changed. (claude@claude-sonnet-5-5)
