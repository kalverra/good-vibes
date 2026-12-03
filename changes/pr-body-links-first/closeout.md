# Close-out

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

`change.RenderPRBody` seeds the body with the bare link line, then Intent, Changes, Notes, and the provenance
trailers. `buildPRLinks` returns no link for an empty field and no line at all when every field is empty.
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

## Alternatives considered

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
  landing. A first publish, where the ADR exists only on the branch, is covered only at the resolver level with a
  pinned link.
- `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` now say the body opens with live-or-pinned links.
  Older ADRs keep their "footer" wording as history.

## Follow-ups

- Add an end-to-end `pr` test for a first publish: a branch whose ADR exists only on that branch must get a pinned ADR
  link, not a live link that 404s.
- Decide whether `pr-body` and publish should fetch, or warn, when `origin/<default>` is older than the remote, so a
  stale local ref cannot silently emit a dead live link.
- Consider skipping the live `ShowAt` read when the change folder is still present and the document has never been on
  the default branch, to trim the extra git reads per render.
