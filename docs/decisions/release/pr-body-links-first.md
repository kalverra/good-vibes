---
id: adr-pr-body-links-first
title: Put PR body links first and keep them current
type: decision
summary: Lead the description with one compact line of Proposal, Design, and ADR links, then keep the existing Intent, Changes, Notes, and provenance layout.
area: release
touched:
    - internal/change
    - internal/cli
related:
    - change-lifecycle
    - commands
    - run-state
closed: "2026-12-03"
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

## Overview

The PR body now opens with the source links and resolves each one to the newest readable copy.

```mermaid
flowchart LR
  subgraph Before
    B1[PR body] --> B2["Intent · Changes · Notes"]
    B2 --> B3["links last, commit-pinned"]
    B3 -.->|ADR edited after merge| B4[stale ADR]
  end
  subgraph After
    A1[PR body] --> A2["[Proposal] · [Design] · [ADR]"]
    A2 --> A3["Intent · Changes · Notes"]
    A2 --> A4["ADR: live default-branch link"]
    A4 --> A5["Proposal / Design: pinned commit"]
    A5 --> A6[provenance trailers]
  end
```

`change.RenderPRBody` seeds the body with the bare link line, then Intent, Changes, Notes, and the provenance trailers.
`buildPRLinks` returns no link for an empty field and no line at all when every field is empty.
`cli.resolvePRBodyLinksAt` computes one live ref — the locally cached default branch, or for publish the remote default
when the local symref is missing — and links a document there when the remote-tracking ref holds it, otherwise to the
last commit that contained it. `pr-body` stays offline; only publish may fall back to `ls-remote`.

## Consequences

- **Easier:** A reviewer sees Proposal, Design, and ADR links in the first lines of every PR, before the description.
- **Easier:** Merged ADRs link to the default-branch copy, so later edits show without a second stored copy or a link
  history.
- **Easier:** Proposal and Design stay readable after `done` deletes the change folder because their links pin the last
  commit that held them.
- **Harder:** Link resolution now spans local refs, the remote default branch, and two callers with different network
  rules, so a resolver change touches every published body.
- **Harder:** Correctness depends on the remote-tracking ref being current; a stale `origin/<default>` can yield a live
  link that 404s until the next fetch.
- **Revisit:** Whether a render should refresh refs, or whether relying on the next publish after a fetch is enough.

## Alternatives considered later

- **Link every document to the PR head ref.** Follows edits while the branch lives, but 404s after branch deletion and
  can orphan commits under a squash merge. Rejected for live default-branch links plus pinned historical copies.
- **Pin the ADR at its creation commit.** Keeps a review-time link, but shows the pre-merge draft after the ADR is
  amended. Kept only as the fallback when the default branch does not hold the ADR yet.
- **Always link to the default branch.** 404s before the document merges — exactly when a reviewer needs it. Rejected in
  favor of testing existence first.
- **Emit both a live and a pinned link per document.** Two links add noise for a case the ordered fallback already
  covers. Rejected.
- **Put the links in a new `## Links` section.** A heading and vertical space for one line of navigation. Rejected in
  favor of a single line above `## Intent`.

## Implementation notes

- The design's resolver step tested existence with `ShowAt(liveRef, path)` against the local branch name. A feature
  checkout often has no local default branch, or a stale one, so the final fix tests `origin/<branch>` — the ref that
  matches the emitted URL — and a slash-named default branch is covered by a unit test.
- Rendering costs up to one `ShowAt` read per document before the pinned `LastCommitWithPath` call, so a body render
  does more small git reads than before. Each is cheaper than the log walk it precedes.
- The end-to-end `pr` test publishes a branch already merged into the default branch, so it models a republish after
  landing. A first publish, where the ADR exists only on the branch, is covered only at the resolver level with a pinned
  link.
- `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` now say the body opens with live-or-pinned links.
  Older ADRs keep their "footer" wording as history.

## Follow-ups

- Add an end-to-end `pr` test for a first publish: a branch whose ADR exists only on that branch must get a pinned ADR
  link, not a live link that 404s.
- Decide whether `pr-body` and publish should fetch, or warn, when `origin/<default>` is older than the remote, so a
  stale local ref cannot silently emit a dead live link.
- Consider skipping the live `ShowAt` read when the change folder is still present and the document has never been on
  the default branch, to trim the extra git reads per render.

## Docs checked

- docs/reference/run-state.md — not judged
