---
slug: architecture-prose-budget
status: implementing
created: "2026-12-09"
summary: Cap a high-level doc's total prose words and tighten the architecture doc's per-section line cap, so its prose cannot spread across sections.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-09T16:30:37Z"
area: docs
breaking: A changed ARCHITECTURE.md over 12 prose lines in a section or 700 prose words now fails docs lint; trim it, or set max_prose_lines and max_prose_words under [docs.high_level.architecture].
complexity: low
risk: low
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
