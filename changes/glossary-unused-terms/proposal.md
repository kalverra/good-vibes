---
slug: glossary-unused-terms
status: implementing
created: "2026-12-09"
summary: Lint warns on a glossary term no living doc names or links and on a definition over a word cap, and the skills add only terms a reader will meet.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-09T16:30:37Z"
depends_on:
    - trim-high-level-docs
    - cross-file-anchors
area: docs
complexity: medium
risk: low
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
