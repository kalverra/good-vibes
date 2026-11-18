---
slug: readme-doc-checks
status: implementing
created: "2026-11-18"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-18T14:37:37Z"
amends:
    - glossary
    - readme
effort: medium
---

# Run standard doc checks on README.md

## Context

The repository README is the first document a person or agent reads, but good-vibes currently ignores it. The docs
scanner loads files in the living docs folder plus the configured architecture and glossary pages, and skips the root
README because it carries no YAML front matter.

```mermaid
flowchart LR
  DOCS[Living docs tree] --> SCAN[Docs scan]
  HIGH[Architecture and glossary] --> SCAN
  SCAN --> CHECKS[Lint, names, fences, generated regions, guards]
  README[Root README] -.->|unscanned and unguarded| DRIFT[Stale examples, dead names, and reference bloat]
```

Because the README sits outside the scan and has no guard, two failures happen:

1. **Silent drift.** Code samples, command names, flags, config keys, and paths in the README are never checked. In this
   repository, a removed config syntax and an incomplete command list survived in the README while every living doc
   passed `good-vibes check`.
2. **Unchecked quadrant bloat.** Because nothing guards the README, agents freely append new flags, config tables, and
   detailed walkthroughs to `README.md` during ordinary changes instead of putting them in `docs/`.

## Goals and non-goals

**Why now:** We are publishing good-vibes for colleagues, and the README is the front door to the project and to every
repository that adopts the flow.

**Success looks like:**

- The project README is a guarded high-level doc (`guard = "file"`, like `ARCHITECTURE.md`): any edit requires an
  accepted proposal that lists `readme` in `amends`, enforced by `good-vibes check` and the orchestrated final gate.
- The standard doc checks — path and vocabulary name checks, fence checks, unchecked-fence markers, hand-written
  vocabulary table checks, and generated regions — run on the project README during `good-vibes check` and the `docs`
  commands.
- The README needs no YAML front matter (which GitHub renders as a table on the repository home page) and has no
  required section headings, since projects structure their landing pages differently.
- The living-docs concept and the `gv-*` skills teach the high bar for editing `README.md` and two README principles:
  - **Diátaxis front door and signpost:** the README orients the reader and links into the Diátaxis living docs instead
    of duplicating concepts, guides, runbooks, or reference manuals.
  - **Inverted pyramid:** lead above the fold with what the project is, why it exists, and a bare-bones quickstart
    before linking out to deeper docs.

**Non-goals:**

- Requiring fixed section names (such as Standard-Readme headings) in the README.
- Requiring YAML front matter in the README.
- Creating or overwriting `README.md` during `good-vibes init`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B_DOCS[Living docs] --> B_FM[Require front matter] --> B_CHECK[Standard doc checks]
    B_HIGH[Architecture and glossary] --> B_FM
    B_README[Root README] -.->|skipped and unguarded| B_NONE[No checks or guard]
  end
  subgraph After
    A_DOCS[Living docs] --> A_CHECK[Standard doc checks:<br/>names, fences, generated]
    A_HIGH[Architecture and glossary] --> A_CHECK
    A_README[Root README<br/>no front matter, no required sections]:::new --> A_CHECK
    A_GUARD[Accepted proposal declares amends: readme]:::new --> A_GATE{check & final gate<br/>file guard}:::new
    A_GATE --> A_README
    A_SKILL[gv-* skills:<br/>Diátaxis front door + inverted pyramid]:::new --> A_README
  end
  classDef new stroke-width:3px
```

Add `readme` (`README.md`) to the default high-level docs with `guard = "file"`, no template, no required sections, and
optional YAML front matter, and run the standard body checks (names, vocabularies, fences, fence markers, hand tables,
and generated regions) against it. Pair the file guard and mechanical checks with README guidance in the living-docs
concept doc, `AGENTS.md`, and the `gv-*` skills covering the Diátaxis front-door role, inverted-pyramid structure, and
when a change warrants `amends: [readme]`.

**Why this way.** Reusing the high-level doc scan, `guard = "file"`, and body checks gives `README.md` the same high bar
as `ARCHITECTURE.md` and the same verification rules as `docs/` without inventing a second mechanism. Guarding the file
stops agents from treating `README.md` as a changelog or flag dump during routine feature work, while optional front
matter and empty required sections respect how GitHub renders repository landing pages.

**Why `effort: medium`.** It coordinates config defaults, front-matter-optional loading in the docs scanner, lint and
index behavior when a high-level doc has no front matter, high-level guard rules in the skills and `AGENTS.md`, and
updates to the living-docs concept and reference docs.

**Why `amends: [glossary, readme]`.** This change updates the **Living docs** term in the glossary to include the root
README alongside the architecture and glossary docs, and authorizes the `README.md` update in the working tree once the
`readme` file guard is active.
