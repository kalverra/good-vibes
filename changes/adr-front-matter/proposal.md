---
slug: adr-front-matter
status: implementing
created: "2026-11-25"
accepted_by:
    - adam
accepted_at: "2026-11-25T19:03:38Z"
depends_on:
    - decision-areas
area: docs
complexity: medium
risk: medium
---

# Carry dates, tickets, and better summaries into ADRs

## Context

An ADR's front matter is how a reader decides whether to open it. Today it is thin, and it throws away facts the change
already had.

- **No date.** The ADR says nothing about when it was decided. The only way to order ADRs is the file name, so the maps
  list them alphabetically, and nobody can ask "what was decided this week." The date exists in git, one lookup away.
- **Lost links.** A proposal can carry `tickets` and `depends_on`. `good-vibes done` drops both when it renders the ADR.
  A person who searches by ticket finds nothing, and "what did this build on" has no answer.
- **Weak summaries.** The summary is the first sentence of the Decision section, and it is the only text on a map line.
  Of 117 ADRs, 4 are cut off at a list marker, such as `…and automatic historical provenance on ADRs: 1.`, and 11 more
  are under 40 characters, such as `Replace modes with profiles.` and `Make --in optional.` The splitter treats `1.` as
  the end of a sentence, and nothing checks whether a sentence says anything.

Provenance is not on this list. Close already records `touched` paths and `related` living docs for every ADR since
2026-11-19, 22 of 22. The 95 older ones predate that feature, and git traces only some of them by slug (`run-lock` and
`tui-run-view` have no commit that names them), so a backfill cannot be both automatic and right.

```mermaid
flowchart LR
  PROP["proposal: tickets, depends_on, no summary field"] -->|good-vibes done| ADR["ADR: id, title, summary, touched, related"]
  ADR -->|"first sentence, split at 1."| MAP["map line: title + summary"]
  ADR -.->|"no date: sort by file name"| MAP
  GIT[git history] -.->|"has the date, unused"| ADR
```

## Goals and non-goals

Goals:

- A reader can see when an ADR was decided and read the newest first.
- A reader can find the ADRs for a ticket and see what an ADR built on.
- Every map line says what the ADR changed, in one whole sentence, and lint reports one that does not.
- Existing ADRs get a date from git in one deterministic step, and the cut-off and thin summaries are fixed once.

Non-goals:

- No backfill of `touched`, `related`, `tickets`, or `depends_on` on older ADRs. Git cannot recover them reliably, and
  the date is the one fact it can.
- No renaming of ADR files or ids, and no date in the file name.
- No second grouping axis, such as tags. Areas already group ADRs.
- No staleness signal ("this ADR is older than the code it touches"). The date makes one possible later.

## Decision

Close writes three things the binary already knows into the ADR: the date it closed, the proposal's tickets, and the
ADRs the change built on. The proposal gains one optional field, `summary`, for the sentence a map line shows. The maps
and the lookup commands then sort by date and filter by it.

```mermaid
flowchart LR
  PROP["proposal: tickets, depends_on"] -->|good-vibes done| ADR["ADR: id, title, summary, touched, related"]
  ADR -->|"first sentence"| MAP["map line: title + summary, by file name"]
```

```mermaid
flowchart LR
  PROP["proposal: tickets, depends_on, summary NEW"] -->|good-vibes done| ADR["ADR: closed, tickets, builds_on NEW"]
  CLOCK["close date"] --> ADR
  GIT[git history] -->|"docs dates, once per repo NEW"| ADR
  ADR -->|"summary, else first whole sentence"| MAP["map line: date + title + summary, newest first"]
  LINT["lint: summary rules NEW"] -.-> ADR
  ADR --> LOOKUP["docs list --since, --ticket; docs for, newest first"]
```

The date is a front matter field, not a file name prefix. A file's path is its identity, and the change before this one
removes the need to browse by name. The proposal's summary is optional because the first sentence is right most of the
time, and an agent that writes the proposal knows best what is now true. Lint checks the result instead of trusting
either source: a summary that ends at a list marker, and one that is too short to say anything, both get a finding.

It beats the obvious alternatives. Deriving the date from git on every read is slow and fails outside a repo, so the
date is written once and stored. Fixing summaries only in lint would leave 15 map lines wrong until someone rewrites
them, so the splitter is fixed too, and a short pass rewrites the rest. A required `summary` on every proposal adds a
field for the 90% of changes where the first sentence is already fine.

`complexity` is `medium`. The change spans the proposal, the close recipe, lint, the map and lookup commands, and a git
reader, and the worker must keep the maps stable across the change before it. `risk` is `medium`. The close step runs at
the end of every orchestrated run, and the date command rewrites every ADR. Unit tests cover the renderer, lint, and the
sort well, and git reverts the rewrite; the part tests cover least is how the new map lines read to an agent.
