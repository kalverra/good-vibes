---
id: adr-glossary-unused-terms
title: Flag glossary terms no doc uses
type: decision
summary: Lint warns on a glossary term no living doc names or links and on a definition over a word cap, and the skills add only terms a reader will meet.
area: docs
touched:
    - .agents/skills/gv-design
    - .agents/skills/gv-docs
    - .agents/skills/gv-docs-prune
    - .agents/skills/gv-implement
    - AGENTS.md
    - internal/config
    - internal/docs
    - internal/docs/testdata/glossary-pretrim
    - internal/markdown
    - internal/templates
    - internal/templates/files
    - internal/templates/files/skills/design
    - internal/templates/files/skills/docs
    - internal/templates/files/skills/docs-prune
    - internal/templates/files/skills/implement
related:
    - agent-access
    - change-lifecycle
    - config
    - configuration
    - doc-front-matter
    - herdr
    - install
    - living-docs
    - markdown
    - orchestrated-runs
closed: "2026-12-09"
builds_on:
    - adr-trim-high-level-docs
    - adr-cross-file-anchors
---

# Flag glossary terms no doc uses

## Context

Glossaries in repos that use good-vibes fill up with code names. This repo's reached 99 terms and 4,786 words, and
[trim-high-level-docs](../../docs/decisions/docs/trim-high-level-docs.md) found twelve terms that no living doc used,
nothing linked, and no command printed. The [concise docs ADR](../../docs/decisions/docs/concise-docs.md) reports the
same failure in `pr-triage`, whose glossary reached 737 lines of internal helper names.

Three things drive it:

- **Adding is free and removing is gated.** The guard lets any new term through but blocks a removal without an accepted
  change. Terms come in one at a time and never leave.
- **The rule to add has no filter where agents read it.** The managed `AGENTS.md` block says "Add a glossary term when
  you coin it." The design skill says the same. The docs skill does say "not internal helper or struct names," but in
  one clause, with no test an agent can apply. Every new type name looks like a coined term.
- **Nothing measures it.** Lint checks that each term is unique and defined. It does not check whether any doc uses the
  term or how long the definition runs. The prune skill's step 8 asks an agent to look for helper names, but gives it no
  list and no way past the guard, so the last sweep skipped it.

Planners pay on every read: the planning skills load the whole glossary before each proposal and design.

```mermaid
flowchart LR
  CODE[new type or function] -->|"add a term when you coin it"| GLOSS[glossary]
  GLOSS -->|guard blocks removal| GLOSS
  LINT[docs lint: unique and defined only] -.->|no signal| GLOSS
  PRUNE[prune skill step 8] -.->|no list, blocked by guard| GLOSS
  GLOSS -->|read in full| PLAN[every planner]
```

## Goals and non-goals

**Why now:** The trim of this repo's glossary is accepted, and it just showed which terms go and why. The test it used
is mechanical, so it can ship as lint before consuming repos repeat the bloat.

**Success looks like:**

- `docs lint` warns on a glossary term whose name no living doc uses and no doc links. Decision docs, generated content,
  and the glossary itself do not count as use. On this repo's glossary before the trim, it flags the twelve terms the
  trim cut.
- `docs lint` warns on a definition over a configured word cap, 60 by default, not counting the `_Avoid:_` line.
- Both rules apply to any high-level doc that uses the per-term format, not only one named glossary.
- The managed `AGENTS.md` block and the design, implement, and docs skills give one keep test in the same words: add a
  term only when a reader will meet the word in docs, command output, or config. A code-only name goes in a code
  comment.
- The glossary template's guidance comment states the keep test and the word cap.
- When the prune skill finds these warnings or prose-cap findings in a high-level doc, it drafts a proposal that amends
  that doc and quotes the lint counts, instead of skipping the doc.
- This repo shows no unused-term warnings after the change. A term a person sees but no doc names gets named in the doc
  that covers that output, without editing the glossary.

**Non-goals:**

- Failing a build. Both rules warn; whether a term earns its place is a judgment.
- Scanning code or command output. A term a person sees belongs in the doc that explains that output, so a doc is the
  one place to look.
- Changing the guard, so adding a term stays free.
- Removing terms from any glossary. That stays a reviewed change.
- A docs stats command. The lint findings carry the counts a proposal needs.

## Decision

Measure the glossary the way the trim did, and teach the rule where agents add terms.

```mermaid
flowchart LR
  subgraph Before
    B1[skills: add a term when you coin it] --> BG[glossary grows]
    B2[lint: unique and defined] -.-> BG
    B3[prune step 8: skipped] -.-> BG
  end
  subgraph After
    A1[skills and AGENTS block: keep test]:::new --> AG[glossary]
    A2[lint: unused term, long definition]:::new -->|warnings| AG
    A3[prune step 8: drafts an amending proposal]:::new -->|uses lint counts| AG
  end
  classDef new stroke-width:3px
```

The skill text says what to add; lint finds what slipped through; the prune skill turns findings into a reviewed change.
Each part fails without the others. The docs skill already warned against helper names, and the glossary grew anyway. A
lint rule alone would flag terms that the next change re-adds. Neither gets a removal past the guard.

This beats two alternatives:

- **Making additions need an amendment too.** It stops growth but taxes every real new term: each one would wait on a
  person accepting an amendment, so agents would stop adding the words that matter.
- **Flagging terms that match a code identifier.** Run and Phase are both domain words and Go types, so it misfires on
  the words that matter most.

Complexity is `medium`: the matcher must agree with how people spell terms in prose (case, hyphen or space, plural), and
the rule text must match across the embedded skills, their repo copies, the `AGENTS.md` block, and the generated config
reference. Risk is `low`: both rules only warn, the matcher has unit tests on fixed fixtures, and wrong skill text
changes guidance, not behavior.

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

## Docs checked

- docs/concepts/configuration.md — still true: it covers config layers and merge order. The change adds one key (`max_entry_words`) to the high-level doc table and changes no layer, env, or profile rule. The key is documented in `docs/reference/config.md`. (docs:claude@claude-sonnet-5-5)
- docs/concepts/living-docs.md — updated
- docs/guides/agent-access.md — still true: the fix rewords step 6 and the glossary bullet in the embedded `docs` skill. The guide covers how `guide` prints skills and how stubs install, and none of that changes. The r1 docs pass already approved it. (docs:claude@claude-sonnet-5-5)
- docs/guides/markdown.md — still true: it covers the Markdown standard, rumdl, and where linting runs. The new `markdown.VisibleText` is an internal helper for the glossary lint and changes no rule, config, or lint path this guide describes. (docs:claude@claude-sonnet-5-5)
