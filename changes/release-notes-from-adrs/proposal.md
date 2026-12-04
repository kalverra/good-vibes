---
slug: release-notes-from-adrs
status: implementing
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
area: release
complexity: medium
risk: low
---

# Build release notes from the ADRs

## Context

GoReleaser builds the changelog from commit subjects and drops commits that start with `docs:`, `test:`, `ci:`, or
`chore:`. This repo does not use those prefixes, so the filter drops nothing. A release would list hundreds of subjects
such as "Shrink the start plan characterization test". `main` has 667 commits and no tag.

The repo already has a better record. Every change closes into one ADR with a title, a one-sentence summary, a `closed`
date, an `area`, and a `replaces` list. That is what a reader of release notes wants: what changed and why, grouped by
subject.

```mermaid
flowchart LR
  COMMITS[667 commit subjects] -->|unfiltered| NOTES[release notes: noise]
  ADRS[ADRs: title, summary, area, closed] -.->|unused| NOTES
```

## Goals and non-goals

**Why now:** the first team release needs notes people will read, and every later release repeats the need.

**Success looks like:**

- One command prints notes for a range of tags, built from the ADRs that closed in that range, grouped by area.
- Each entry gives the title, the summary, and a link to the ADR.
- An ADR that replaces another says so, so a reader sees what was reversed.
- Changes marked as breaking get their own section at the top.
- The release workflow uses this output as the GitHub release body.
- Any repo using good-vibes can run the same command for its own releases.

**Non-goals:**

- Versioning or tagging. That is `release-cadence`.
- Listing commits that close no change. A small fix with no ADR does not appear.
- A `CHANGELOG.md` file. The GitHub release and the ADRs are the record.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BC[commits] --> BG[GoReleaser changelog] --> BR[release body]
  end
  subgraph After
    AT[tag range] --> AA[ADRs added in range]:::new
    AA --> AN[good-vibes release notes]:::new
    AN --> AR[release body]
  end
  classDef new stroke-width:3px
```

Add a release notes command that finds the ADRs added between two refs, using git rather than `closed` dates so a
release holds exactly what its tag holds. Add a way for a proposal to mark itself as breaking, carried into the ADR. The
release workflow passes the output to GoReleaser as the release notes.

**Why this way.** ADRs are curated, one per change, and already say why. Switching the team to conventional commits
would need a new habit and still gives one line per commit, not per change. Hand-written notes skip releases.

**Why `medium` complexity.** It joins git history with the ADR record, adds a front-matter field that flows from
proposal to ADR, and wires the release workflow.

**Why `low` risk.** It only produces text, a wrong note is easy to fix on the release page, and tests can pin the output
for a fixture repo.
