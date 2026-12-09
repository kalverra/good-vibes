---
slug: cross-file-anchors
status: implementing
created: "2026-12-09"
summary: Docs lint checks that a link into another Markdown file's heading names a heading that exists there.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-09T16:30:37Z"
area: docs
complexity: medium
risk: low
---

# Check links into another doc's headings

## Context

A link like `[Turn](../../GLOSSARY.md#turn)` breaks silently when someone renames or removes the heading. `rumdl`'s
MD051 checks anchors only within the same file, and MD057 checks only that the target file exists. Nothing in
`good-vibes check` follows the fragment into the other file.

This repo has 55 such links, 49 of them in living docs. They point mostly at glossary terms, concept sections, and
reference entries: the headings that prune and trim changes edit. The
[trim-high-level-docs](../trim-high-level-docs/proposal.md) design first assumed the link check would catch a removed
glossary anchor. A probe showed it does not, so that design now relies on a hand-run grep. Every consuming repo that
renames a heading has the same gap, and the broken link shows up only when a reader clicks it.

```mermaid
flowchart LR
  DOC[doc] -->|"GLOSSARY.md#turn"| TARGET[GLOSSARY.md]
  MD057[MD057: file exists] -->|checked| TARGET
  MD051[MD051: same-file anchors only] -.->|not checked| FRAG["#turn heading"]
```

## Goals and non-goals

**Why now:** Two prune changes in a row edit headings that other docs link to. The guide and concept sweep moved
sections, and the glossary trim removes terms. A deterministic check is cheap and stops these changes from shipping
broken links.

**Success looks like:**

- `docs lint` reports a link from a linted doc to another Markdown file in the repo whose fragment matches no heading
  there. The finding names the link, the target file, and the missing anchor.
- Anchors match the GitHub heading slugs `rumdl` MD051 uses, so a link both tools see gets the same verdict.
- A broken link in a living doc follows the normal lint levels: an error when the change touched the doc, a warning
  otherwise. A broken link in a decision doc is always a warning, because ADRs are history and their links may rot.
- This repo's 55 links pass, and a fixture with a renamed heading fails.
- The trim design's hand-run anchor grep can be replaced by `good-vibes check`.

**Non-goals:**

- External URLs, and links outside the docs lint scans.
- Anchors set by explicit HTML ids or other non-heading anchors. A fragment that matches no heading is reported, and a
  doc that needs one can link the file without the fragment.
- Rewriting links when a heading moves.
- Editing ADRs to fix their old links.

## Decision

Add one lint rule that resolves a cross-file fragment against the target file's headings.

```mermaid
flowchart LR
  subgraph Before
    B1[link with file and fragment] --> B2[MD057: file exists]
    B2 --> B3[fragment unchecked]
  end
  subgraph After
    A1[link with file and fragment] --> A2[MD057: file exists]
    A2 --> A3[anchor rule: fragment matches a heading slug]:::new
    A3 -->|living doc| A4[lint level for changed or existing docs]:::new
    A3 -->|decision doc| A5[warning]:::new
  end
  classDef new stroke-width:3px
```

The link parser that moving a doc already uses finds the links, so the rule adds only a slug function and a heading
lookup per target file.

This beats two alternatives:

- **Waiting for `rumdl` to check cross-file anchors.** Its MD051 is per-file by design, and good-vibes cannot ship
  depending on that changing.
- **A rename helper that rewrites links when a heading changes.** It fixes the common case, but a removed heading has
  nothing to rewrite to, and that is the case the prune changes hit.

Complexity is `medium`: the slug must match GitHub's rules exactly, including punctuation, Unicode, code spans in
headings, and the `-1` suffix on repeated headings. A mismatch either misses breaks or flags good links. Risk is `low`:
the rule only reads docs, table tests pin the slug rules, and this repo's 55 links act as a real-world fixture. A false
positive fails lint loudly and does not reach users.
