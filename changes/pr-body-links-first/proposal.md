---
slug: pr-body-links-first
status: implementing
created: "2026-12-03"
accepted_by:
    - adam
accepted_at: "2026-12-03T18:20:17Z"
area: release
complexity: medium
risk: medium
---

# Put PR body links first and keep them current

## Context

Every published PR ends with one line linking its Proposal, Design, and ADR. That line sits below the Notes, so a
reviewer who wants the source material reads the whole description first and then hunts for the links.

The links also point at old copies more often than they should. The ADR link pins a commit from the PR branch, so it
shows the pre-merge draft even after the ADR is amended on the default branch. Proposal and Design links have to pin a
commit because the change folder is deleted at close. But when an ADR already exists on the default branch, the pinned
link still shows the older copy instead of the newest one.

```mermaid
flowchart LR
  BODY[PR body] --> SECTIONS["Intent · Changes · Notes"]
  SECTIONS --> BOTTOM["links at the bottom"]
  BOTTOM --> SNAPSHOT["commit snapshot per doc"]
  SNAPSHOT -.->|ADR edited later| STALE["old ADR copy"]
```

## Goals and non-goals

**Why now:** Every new PR carries this line, so one buried or stale link multiplies across the repository.

**Success looks like:**

- The Proposal, Design, and ADR links open the description on one compact line above `## Intent`.
- Each link shows the newest copy available at render time: a live default-branch link when the document exists there,
  and otherwise the last commit that still contained it.
- Proposal and Design keep working after the change folder is deleted, so their links still resolve to the last
  committed draft.
- Offline, shallow-clone, and non-GitHub runs keep today's behavior: repo-relative paths where a reader can open them,
  and omitted links where they cannot.

**Non-goals:**

- Linking to more than one copy of a document or keeping a link history.
- Supporting non-GitHub forges.
- Watching the default branch for edits after a PR is opened or merged. A later publish re-renders and refreshes the
  body; nothing updates it in the background.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[PR body] --> B2["Intent · Changes · Notes"]
    B2 --> B3[links at the bottom]
    B3 --> B4[commit snapshot per doc]
  end
  subgraph After
    A1[PR body] --> A2["links first"]:::new
    A2 --> A3[Intent · Changes · Notes]
    A2 --> A4[ADR: default-branch link]:::new
    A2 --> A5[Proposal / Design: newest commit]:::new
  end
  classDef new stroke-width:3px
```

Lead the description with one compact line of Proposal, Design, and ADR links, then keep the existing Intent, Changes,
Notes, and provenance layout. Resolve each link to the newest copy that exists when the body is rendered: a document on
the default branch links there so later edits show, and a document that only lives in history links to the last commit
that still contained it. A fresh PR whose ADR exists only on its own branch keeps the pinned link until a publish runs
after the ADR reaches the default branch.

**Why this way.** The source material belongs in the first screenful, and moving the existing line costs nothing. Live
links keep ADRs current without keeping a second copy, while pinning deleted change files is the only way Proposal and
Design stay readable after close. Re-rendering on every publish refreshes whatever moved. Linking every doc to the PR
head was rejected because squash merges and branch deletion can orphan those commits, and bare relative paths were
already rejected because GitHub renders them as 404s.

**Complexity is `medium`** because the work coordinates the renderer's section order with link resolution across three
document kinds and default-branch detection, and those formats must stay aligned.

**Risk is `medium`** because one wrong resolver changes every PR description, and live links depend on refs and remote
state that unit tests only partly model.

## Alternatives considered

- **Link every document to the PR head ref:** Follows edits while the branch exists, but the links 404 once the branch
  is deleted, and a squash merge can leave the referenced commits unreachable. Rejected in favor of live default-branch
  links plus pinned historical copies.
- **Pin the ADR at its creation commit:** Keeps the link readable during review, but it shows the ADR as first written
  even after later edits, which is the stale copy this change removes. Kept only as the fallback when the default branch
  does not have the ADR yet.
- **Put the links in a new `## Links` section:** Adds a heading and vertical space for one line of navigation. Rejected
  in favor of a single line above `## Intent`.
