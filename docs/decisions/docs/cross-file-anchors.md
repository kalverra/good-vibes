---
id: adr-cross-file-anchors
title: Check links into another doc's headings
type: decision
summary: Docs lint checks that a link into another Markdown file's heading names a heading that exists there.
area: docs
touched:
    - internal/docs
    - internal/markdown
related:
    - doc-front-matter
    - living-docs
    - markdown
closed: "2026-12-09"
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

## Overview

`good-vibes docs lint` now resolves a relative `file.md#fragment` link against the headings the target file actually
has. A new `anchor` rule runs as a scan pass, so a renamed or removed heading fails a living doc that links it and warns
in a decision doc. Slugs match `rumdl` MD051's GitHub style, including literal code-span content.

```mermaid
flowchart LR
  LINK["link: GLOSSARY.md#turn"] --> RULE[anchor rule in Scan.Lint]
  RULE --> PARSE{relative .md path<br/>with a fragment?}
  PARSE -->|no| SKIP[skip: MD051 or MD057 owns it]
  PARSE -->|yes| TARGET[target anchors:<br/>scan Body, else file read once<br/>and front matter stripped]
  TARGET --> SLUG[markdown.Slug / markdown.Anchors]
  SLUG --> MATCH{fragment matches,<br/>case ignored?}
  MATCH -->|yes| OK[no finding]
  MATCH -->|no| SEV{doc kind}
  SEV -->|decision doc| WARN[warn]
  SEV -->|living doc| LEVEL[changed / existing level]
```

## Consequences

- **Easier:** a cross-file anchor link that rots now fails `good-vibes check` and `docs lint` with the destination,
  target path, and missing anchor named, instead of surfacing only when a reader clicks.
- **Easier:** prune and trim changes can rely on deterministic lint rather than a hand-run `rg` over glossary links.
- **Easier:** `markdown.Anchors` and `markdown.Slug` are reusable by any future doc command that needs heading identity.
- **Easier:** a broken link in an ADR never blocks a change, so history can keep links that rotted.
- **Harder:** the slug rules must track `rumdl`'s GitHub style. An upstream change to MD051's anchor handling turns
  into a mismatch that either misses breaks or flags good links.
- **Harder:** a non-ASCII heading written in decomposed form disagrees with a precomposed fragment, because neither
  `Slug` nor the matcher normalizes Unicode. No scanned doc has such a heading today.
- **Revisit:** repeat numbering follows `rumdl` exactly, so `Usage`, `Usage-1`, `Usage` yields two `usage-1` anchors.
  GitHub avoids that collision; we chose parity with the linter that owns same-file links.

## Alternatives considered

- **Wait for `rumdl` to check cross-file anchors.** Its MD051 is per-file by design, and good-vibes would be shipping
  on a promise to change that. Rejected.
- **Rewrite links when a heading moves.** A rename helper fixes the common case, but a removed heading leaves nothing
  to rewrite to, and removed headings are what the prune changes actually hit. Rejected.
- **A config key to tune the rule.** The existing `off`, `warn`, and `error` levels already cover it, so a fourth knob
  would add surface without a use. Rejected.
- **A per-doc rule inside `lintDoc`.** It would need the target cache threaded through an already long parameter list;
  a `Scan` method keeps the cache local. Rejected.

## Implementation notes

- The design estimated 99 cross-file anchor links. The measured tree has 73 fragment links, of which 55 cross-file
  (49 in living docs) and 18 bare same-file fragments left to MD051. All 55 resolve. The proposal, design, and
  living-docs concept now carry the measured numbers.
- The design described stripping underscore emphasis at word edges but did not anticipate code spans. `Slug` protects
  code-span underscores with a sentinel and applies a proper CommonMark backtick-run match, so `` `__init__` ``,
  `` `_meta` ``, and `` `a_b_` `` keep every underscore while ordinary emphasis still drops its markers.
- `good-vibes fix --fast` skips generated regions, so the `LintRules` reference list needed a plain `good-vibes fix`
  run; a later `verify markdown` pass re-wrapped two generator lines.
- `docs lint --all` still exits 1 in this worktree on a pre-existing finding unrelated to this change:
  `ARCHITECTURE.md` is 907 prose words against a 700 cap, plus `summary-short` and `area-size` warnings. It reports no
  `anchor` finding.
- Setext headings produce no anchor and an emoji-only heading slugs to nothing, so a link to either is still reported.
  `rumdl`'s config forces ATX, so a compliant repo does not hit the first case.
- Explicit HTML anchors (`<a id="x">`) are not headings and are reported; the fix today is a heading or a link without
  the fragment.

## Follow-ups

- **Normalize Unicode in slugs.** Normalize heading text and fragments to NFC, or compare normalized forms, so a
  decomposed non-ASCII heading and a precomposed fragment agree with `rumdl`; add a table case with an accented
  heading.
- **Retire the trim change's hand-run grep.** `changes/trim-high-level-docs/design.md` still says no check follows
  cross-file anchors and verifies with an `rg`. Rewrite that line to use `good-vibes docs lint --all` and drop the
  "the worker rewords a heading" risk it guards by hand.
- **Settle the `ARCHITECTURE.md` prose budget.** Bring the doc under the 700-word cap, or record a deliberate
  override, so a full `docs lint --all` exits 0.
- **Decide on explicit HTML anchors.** Either resolve `<a id="x">` (and `<a name="x">`) as anchors or document a
  supported way to link a hand-placed anchor without tripping the rule.
- **Align repeat numbering with GitHub if `rumdl` moves.** If MD051 adopts collision-avoiding suffixes, update
  `markdown.Anchors` and its repeat test together so the two stay in step.

## Docs checked

- docs/concepts/living-docs.md — updated
- docs/guides/markdown.md — still true: it covers the rumdl rules, how to run the linter, and where linting runs. The fix only changes how the internal `markdown.Slug` helper handles underscores in code spans. That does not change rumdl config or where it runs, and the guide describes neither. (docs:claude@claude-sonnet-5-5)
