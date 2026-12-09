# Close-out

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
