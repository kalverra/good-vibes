---
slug: concise-docs
status: implementing
created: "2026-11-19"
accepted_by:
    - adam
accepted_at: "2026-11-19T16:14:32Z"
effort: medium
---

# Keep living docs concise and non-duplicative

## Context

Living docs grow by accretion. Each change appends sentences to existing pages or adds new ones, and nothing pushes back
on repeated facts or local code details leaking into prose. Today's doc checks catch structure, stale generated regions,
and single-file line caps, while final reviewers only judge whether touched docs went stale.

The result shows up fast in real repositories. In `pr-triage`, living docs reached 9,640 lines: almost every feature has
a ~200-line concept doc and a 200-to-540-line reference doc that restate the same rules side by side, root-level manuals
duplicate them a third time, and the glossary grew to 737 lines of internal helper names. Even in `good-vibes`, the main
orchestration concept doc sits at 1,222 lines behind a budget override.

Two gaps drive this bloat:

1. **No single-owner rule or compaction path.** Agents restate rules across concept, reference, and root docs instead of
   linking to one home, and there is no workflow to prune accumulated duplication.
2. **No boundary between living docs and code comments.** Because our guidance says "explain what code cannot" without
   mentioning comments, agents put local function-level invariants (batch sizes, edge-case guards, parser quirks) into
   long reference docs instead of next to the code they protect.

```mermaid
flowchart LR
  CH[each change] -->|append prose| DOCS[living docs]
  CH -->|local invariants| DOCS
  DOCS --> LINT[lint: per-file caps only]
  DOCS --> REV[final reviewer: staleness only]
  LINT --> BLOAT[cross-doc duplication,<br/>bloated glossaries,<br/>sticky overrides]
  REV --> BLOAT
```

## Goals and non-goals

**Why now:** Repositories using `good-vibes` over dozens of changes are hitting the exact spec-bloat failure mode the
tool was built to avoid. Fixing the writing rules, review checks, and cleanup flow now stops living docs from turning
into verbose code mirrors.

**Success looks like:**

- Clear, shared guidance across the living-docs concept, writing skills, and reviewer prompts on two rules:
  **one home per fact** (link instead of restating) and a **three-way split** between code comments (local invariants),
  living docs (cross-cutting contracts and user surfaces), and ADRs (historical trade-offs).
- Tighter guidance on what earns a glossary entry (domain vocabulary, not internal helpers) and what belongs in a
  reference doc (external contracts, not line-by-line control flow).
- Cheap, deterministic bloat signals in doc linting: flag overlapping code coverage across living docs, untracked
  top-level markdown manuals outside the docs tree, and stale or excessive budget overrides.
- Final reviewers check for duplication and code-retelling alongside staleness when judging docs.
- A dedicated doc-pruning skill that audits the whole docs tree and glossary together, consolidates repeated facts,
  moves local invariants to code comments, and retires unnecessary overrides.

**Non-goals:**

- Enforcing prose conciseness with an LLM inside `good-vibes check` or blocking CI on subjective style judgments.
- Automatically rewriting docs or deleting text without a human or change reviewing the diff.
- Changing how ADRs are written or retroactively editing historical decisions.
- Turning code comments into a required lint rule.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BW[agent writes docs] --> BL[lint: per-file caps]
    BL --> BR[reviewer: staleness only]
    BR --> BD[docs grow by accretion]
  end
  subgraph After
    AW[agent writes docs<br/>one-home + comment split]:::new --> AL[lint: caps + coverage overlap<br/>+ untracked manuals]:::new
    AL --> AR[reviewer: staleness,<br/>duplication, code-retelling]:::new
    AR --> AD[concise living docs]
    AP[doc-pruning skill<br/>periodic whole-tree pass]:::new --> AD
  end
  classDef new stroke-width:3px
```

Combine three lightweight layers so conciseness holds both during normal changes and over time:

1. **Clear boundaries in skills and prompts.** Establish the one-home-per-fact rule and the comment vs. living-doc vs.
   ADR boundary in the docs principles, writing skills, and final-reviewer prompt so agents stop pouring local
   invariants and repeated prose into `docs/`.
2. **Deterministic signals in lint.** Add cheap structural warnings for the main predictors of duplication — multiple
   living docs covering the same code paths, and stray root-level manuals sitting outside the docs tree — while keeping
   them configurable so intentional pairs stay quiet when declared.
3. **A dedicated pruning skill.** Ship a doc-pruning skill that reads the docs tree and glossary as a whole to collapse
   accumulated duplication, push local invariants back into code comments, and shrink budget overrides.

**Why this way.** Relying only on tighter line caps pushes agents to add budget overrides or split one bloated doc into
three; relying only on a cleanup skill lets bloat pile up on every change. Pairing clear writing boundaries, cheap
structural signals, and an on-demand pruning pass gives each participant the work it does best without adding slow LLM
checks to linting.

**Why `medium`.** It coordinates across the docs linter, config defaults, final-reviewer prompts, and embedded skills
while calibrating overlap warnings so legitimate concept-and-reference pairs do not produce noisy false positives.
