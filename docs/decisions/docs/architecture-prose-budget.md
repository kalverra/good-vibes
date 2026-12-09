---
id: adr-architecture-prose-budget
title: Give the architecture doc a whole-doc prose budget
type: decision
summary: Cap a high-level doc's total prose words and tighten the architecture doc's per-section line cap, so its prose cannot spread across sections.
area: docs
touched:
    - internal/config
    - internal/docs
    - internal/markdown
    - internal/templates
    - internal/templates/files
related:
    - config
    - configuration
    - doc-front-matter
    - living-docs
    - markdown
closed: "2026-12-09"
breaking: A changed ARCHITECTURE.md over 12 prose lines in a section or 700 prose words now fails docs lint; trim it, or set max_prose_lines and max_prose_words under [docs.high_level.architecture].
---

# Give the architecture doc a whole-doc prose budget

## Context

`ARCHITECTURE.md` is meant to be a map, with prose adding only what a diagram cannot. The only limit on its prose is
`max_prose_lines`, 25 non-blank lines a section in the embedded default. The count runs per `##` section and includes
subsection headings and comments, so it measures structure, not prose. This repo's copy grew to 907 words of prose, and
the cap was raised to fit it rather than the doc cut: Code map counts 25 lines and Cross-cutting concerns 23. The
`trim-high-level-docs` change cuts it to under 550 words and sets this repo's cap to 10, which needs the per-heading
count, so the trim waits on this change. Every other repo still gets 25.

A per-section cap also misses the way the doc grows. Each change adds a few lines to whichever section it touches, and a
doc with 13 sections at 20 lines each passes. Nothing limits the total a planner reads before every proposal and design.

```mermaid
flowchart LR
  CHANGE[each change] -->|a few lines| SECTIONS[sections, each under 25 lines]
  SECTIONS --> TOTAL[total prose: no limit]
  TOTAL -->|read first| PLAN[every planner]
```

## Goals and non-goals

**Why now:** The trim measured what a lean architecture doc needs: under 550 words, and no section over 10 lines.
Shipping a default near that number stops other repos from reaching 900 words before anyone notices.

**Success looks like:**

- A high-level doc can set `max_prose_words`, a cap on prose words across the whole doc, outside code fences and HTML
  comments. `0` means no cap, as with `max_prose_lines`.
- The embedded architecture defaults become 12 prose lines a section and 700 prose words in total. The glossary and
  README stay uncapped.
- A doc over either cap gets a finding that names the count and the cap, at the normal lint level for changed and
  existing docs.
- The architecture template's guidance comment states both caps.
- The generated config reference documents the new key.
- The line cap counts visible prose under each heading of any level, leaving out headings, fences, and comments.
- This repo's untrimmed `ARCHITECTURE.md` gets only a warning from the word cap, because the doc is unchanged here. The
  trim lands next and passes with 10 lines and 700 words.
- The breaking note tells an upgrading repo how to trim its doc or raise the caps.

**Non-goals:**

- Word caps for the glossary. `glossary-unused-terms` caps each definition instead.
- A README cap. A README's length depends on the project, and the readme guard already gates edits to it.
- A warning on a config value that repeats its default. It would have caught this repo's redundant override, but it is a
  separate rule across all config.
- Measuring diagram size.

## Decision

Add a whole-doc word cap beside the per-section line cap, and lower the architecture defaults to numbers a lean doc
meets.

```mermaid
flowchart LR
  subgraph Before
    B1[max_prose_lines: 25 a section] --> B2[total prose: unlimited]
  end
  subgraph After
    A1[max_prose_lines: 12 a section]:::new --> A3[lint finding]
    A2[max_prose_words: 700 in total]:::new --> A3
  end
  classDef new stroke-width:3px
```

The section cap stops one long essay, and the word cap stops many short ones from adding up. The 700-word default leaves
room over the trimmed 550 for a larger project's code map. The 12-line default sits just over the 10 the trim reached,
for the same reason.

This beats two alternatives:

- **Only lowering `max_prose_lines`.** Thirteen sections at 12 lines still add up to an essay, and a lower section cap
  pushes writers to split sections instead of cutting.
- **Capping total written lines, as doc types do.** Lines count diagrams, so a doc would trade a diagram for prose to
  fit. A word cap outside fences counts only the prose.

Complexity is `low`: one new key that follows the existing `max_prose_lines` pattern through config, lint, template, and
reference. Risk is `low`: lint unit tests catch a miscount, and an over-cap doc fails loudly with its numbers. The blast
radius is a lint error on a consuming repo's next architecture edit, which the breaking note covers.

## Overview

The architecture doc gained a whole-doc word cap beside its per-heading line cap, and both caps now count only visible
prose.

```mermaid
flowchart LR
  subgraph Before
    B1["max_prose_lines: 25<br/>per ## section"] --> B2["counts headings and comments,<br/>no total"]
    B2 --> B3["total prose: unlimited"]
  end
  subgraph After
    A0["embedded defaults: architecture 12/700<br/>glossary and readme 0"] --> A1["markdown.ProseSections<br/>visible text, split at every heading"]
    A1 --> A2["per-heading line cap"]
    A1 --> A3["whole-doc word cap"]
    A2 --> A4["prose finding<br/>with count and cap"]
    A3 --> A4
    A5["config key, lint rule text,<br/>template comment, generated references"] --> A0
  end
```

## Consequences

- **Easier:** A doc's total prose is bounded, so many short sections can no longer add up to an essay.
- **Easier:** The line cap measures what a reader sees: each heading's own prose, without headings, fences, HTML
  comments, generated regions, or indented code.
- **Easier:** One counter, `ProseSections`, supplies both numbers, so the two caps cannot drift apart.
- **Easier:** A fresh repo starts with a 12-line, 700-word architecture budget and a template comment that states it.
- **Easier:** A finding names the count and the cap, so a writer sees how far over the doc is.
- **Harder:** A changed `ARCHITECTURE.md` over either cap fails lint by default, and repos on the embedded defaults
  inherit 12/700 on their next architecture edit. The breaking note is the only migration.
- **Harder:** This repo already fails its own CI check: `docs lint --all` errors on `ARCHITECTURE.md` at 907 words
  against 700 until the trim lands. Plain `docs lint` warns only, because the file is unchanged here.
- **Harder:** Words are whitespace tokens, so a link or code span spends budget by token count; a link-heavy doc runs
  out sooner than a reader would guess.
- **Harder:** Both caps report under the `prose` rule, so a doc over both prints two findings and a writer fixes them
  together.
- **Revisit:** Whether 700 words leaves enough room for a larger project's code map once a few repos adopt it.
- **Revisit:** Whether text before the first heading should count against the line cap; today it does, reported as
  `text before the first heading`.
- **Revisit:** Whether this repo's own `max_prose_lines = 25` override earns its place now that the default is 12. The
  trim change rewrites that block.

## Alternatives considered

- **Only lowering `max_prose_lines`.** Thirteen sections at 12 lines still add up to an essay, and a tight section cap
  pushes writers to split sections instead of cutting prose.
- **Capping total written lines, as doc types do.** Lines count diagrams, so a writer would trade a diagram for prose to
  fit. The word cap counts only visible prose outside fences.
- **A separate `prose-words` rule name.** It documents a second rule for one concern, and a person fixes both findings
  the same way.
- **Keeping the per-`##` line count at a lower cap.** A `##` with five `###` concerns would have seven lines left for
  all five, pushing concerns into unlabeled prose or forcing the cap back up. The per-heading count matches the way the
  proposal measured sections.
- **Keeping `markdown.ProseLines` beside the new counter.** Its only caller moved to `ProseSections`, so it and its test
  were deleted rather than left as a second counting path.

## Implementation notes

- The plan expected this repo's untrimmed `ARCHITECTURE.md` to draw only a warning. Plain `docs lint` does warn at 907
  words, but `docs lint --all`, which CI uses, treats every doc as changed and errors. The repo's full check therefore
  fails until `trim-high-level-docs` lands.
- The design said the trim would pass with "10 lines and 700 words". 700 is the embedded default, but this repo's
  `good-vibes.toml` still overrides `max_prose_lines = 25`; the trim owns lowering that override and cutting the doc.
- The design's fallback to keep `ProseLines` if anything else needed it did not apply: the high-level lint pass was its
  only caller.
- `good-vibes fix --fast` skips generation, so editing `defaults.toml` or `docgen.go` without a non-fast `fix` leaves
  `docs/reference/config.md` and `docs/reference/doc-front-matter.md` stale. Both phases regenerated with a non-fast
  fix.
- A `##` whose `###` subsections each fit the line cap can still exceed 12 lines in total. The word cap is the only
  bound on that, and it applies to the whole doc.
- The proposal's links to the sibling change proposals are plain code spans because those folders disappear when the
  changes close; a durable reference would point at their ADRs.

## Follow-ups

- **Trim this repo's architecture doc.** `trim-high-level-docs` already waits on this change: cut `ARCHITECTURE.md` from
  907 prose words to under 550, set `max_prose_lines = 10` in `good-vibes.toml`, and rewrite that block's stale "default
  cap of 10" comment. It clears the `docs lint --all` error this change leaves behind.
- **Recheck the 700-word default after adoption.** Once a few repos with larger code maps run the new cap, decide
  whether 700 still fits; if not, propose a higher default rather than making every large repo override the key.
- **Warn on a high-level override that repeats its default.** This change listed that warning as a non-goal. It would
  have caught this repo's redundant `max_prose_lines = 25` when 25 was the default, and it would catch the same mistake
  under the new numbers.

## Docs checked

- docs/concepts/configuration.md — still true: it covers config layers, env names, and profiles. The fix only rewords a
  comment in `defaults.toml` that renders into the config reference; the concept doc names no high-level cap and is not
  affected. (docs:claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — updated
- docs/guides/markdown.md — still true: it covers the rumdl rules, how to run the linter, and where linting runs. The
  diff swaps `markdown.ProseLines` for `markdown.ProseSections`, which are lint-rule counters, not rumdl behavior, and
  the guide never mentions either one. (docs:claude@claude-sonnet-5-5)
