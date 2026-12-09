# Close-out

## Overview

Two lint warnings now measure what a planner reads, and one sentence tells agents when a term earns a place.

```mermaid
flowchart TD
  KEEP["keep sentence: AGENTS block, design/implement/docs/docs-prune skills, glossary template"] --> ADD["agent decides whether to add a term"]
  CFG["max_entry_words (glossary default 60)"] --> LEN["entries-length"]:::new
  GUARD["guard = entries"] --> LEN
  GUARD --> UNL["entries-unused"]:::new
  VIS["markdown.VisibleText"] --> UNL
  SLUG["markdown.Slug + anchorLink"] --> UNL
  LEN --> WARN["warnings on the entries doc, never errors"]
  UNL --> WARN
  WARN --> PRUNE["gv-docs-prune step 8: draft an --amends proposal from the counts"]
  PRUNE --> EDIT["a reviewed change names the term or removes it"]
  classDef new stroke-width:3px
```

Before this change the glossary only grew: skills said to add a term when you coined it, lint checked only that
entries were unique and defined, and the prune skill had no list to act on. Now the keep test sets the bar where an
agent adds a term, lint reports the terms and definitions that miss it, and the prune skill turns findings into an
amending proposal. Both rules apply to any high-level doc with `guard = "entries"`, not only the glossary.

## Consequences

- **Easier:** a code-only term now shows up on the next `docs lint` instead of waiting for a manual sweep.
- **Easier:** adding a real term still needs no amendment; the keep test has one wording across every place an agent
  reads it.
- **Easier:** the prune skill has a concrete trigger and finding counts, so it drafts a reviewed proposal rather than
  skipping a high-level doc.
- **Easier:** a definition that sprawls stops being a review argument; `entries-length` names the word count.
- **Harder:** a valid new term needs a sentence naming it in a hand-written doc. A mention only inside a generated
  reference, an ADR, a skill, or the glossary itself does not count.
- **Harder:** the matcher only tolerates case, hyphen-for-space, and an `s`/`es` plural. An irregular or differently
  spelled term gets a false warning, which a reviewer must judge.
- **Revisit:** the 60-word cap is a per-doc default, not per entry. A glossary that genuinely needs one long definition
  must raise the cap for every entry.
- **Revisit:** short common terms (`Run`, `Fix`, `Step`, `Gate`) always match, so the rule can never mark their entries
  unused. That is the intended trade.

## Alternatives considered

- **Gate additions behind an amendment.** It would stop growth, turned down because every real new term would wait on a
  person accepting a change, so agents would stop adding the words that matter.
- **Flag terms that match a code identifier.** Run and Phase are both domain words and Go types, so the rule would
  misfire exactly where it matters.
- **Scan code or command output for use.** A term a person sees belongs in the doc that explains that output, so a doc
  is the only place to look.
- **Run `entries-unused` as a per-doc rule with a pre-built index passed through `lintDoc`.** That widens a signature
  every rule shares for one rule's sake; a `Scan` method mirrors `lintCoversOverlap`.
- **Write a second slug or masking walk.** Both would drift: anchors go through `markdown.Slug`, and visible text goes
  through `markdown.VisibleText`, which reuses the same span source as the anchor rule.
- **A `docs stats` command.** Rejected because the lint findings already carry the counts a proposal needs.
- **Ship the pre-trim fixture as `.md`.** `gv-fix` hands rumdl explicit paths, so `.markdownlintignore` cannot keep it
  out of the fixer; a `.txt` suffix keeps the snapshots as test input only.

## Implementation notes

- **The design's use-text rule missed link destinations.** It said to mask generated regions, comments, and fences, but
  it did not say to mask link paths, so a term slug inside a destination into another file counted as a name and the
  unused warning never fired. The fix masks destinations through `markdown.Links` spans, leaving visible link text as
  use and making the anchor rule the only way a destination counts. The anchor tests now use plain `#lane-recorder`
  fragments, with one percent-encoded case left for decoding.
- **The design claimed `good-vibes update` refreshes a `CLAUDE.md` copy.** This repo has none; update refreshed
  `.agents/skills` and the `AGENTS.md` block, and `.claude/skills` already symlinks to the repo skills.
- **Every test glossary now gets `entries-unused`.** `TestLintHighLevelEntries` had to filter to the `entries` rule, and
  `TestLintHighLevelEntriesValid` needed a concept doc that names Run and Lane.
- A term held only inside a generated doc (`commands.md`, `config.md`, `run-state.md`, `doc-front-matter.md`) counts as
  unused. Give it a home in a hand-written concept or guide.
- Any edit to an `entries-unused` or `entries-length` message, or to the `docgen:keys` row for `max_entry_words`, must
  regenerate `docs/reference/doc-front-matter.md` and `docs/reference/config.md`.
- The keep sentence wraps after Markdown reflow, so a search for it needs `rg -U`, not a single-line match.

## Follow-ups

- Fix the two repo warnings this change left: a 38-character `summary-short` on
  `docs/decisions/release/build-version.md`, and the orchestration ADR area at 27 live entries against a 25 cap. Propose
  one change that rewrites the ADR summary and splits the orchestration area.
- Add a per-entry escape for `entries-length`, such as an `_Avoid:_`-style ignore marker or a per-entry word count, so a
  legitimately long definition does not force the whole doc's cap up.
- Broaden the term matcher beyond `s`/`es` plurals and hyphen-for-space if false warnings appear in real repos, and add a
  table test for each new form.
