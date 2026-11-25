---
slug: decision-areas
status: implementing
created: "2026-11-25"
accepted_by:
    - adam
accepted_at: "2026-11-25T18:47:42Z"
amends:
    - glossary
area: docs
complexity: medium
risk: medium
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
