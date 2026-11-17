---
slug: doc-name-check
status: implementing
created: "2026-11-13"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-13T18:33:40Z"
depends_on:
    - generated-docs
effort: medium
---

# Check that names in docs still exist

## Context

Most doc rot is concrete: a doc names a file, flag, command, or config key that was renamed or removed. A reader who
copies `implement.mode` or `implement.worker_harness` gets an error, and nothing told the author. This repo has already
lived it: the config reference keeps a paragraph explaining that `implement.mode` and `implement.worker_harness` are
gone.

Today's lint checks front matter and sections. It never reads the names a doc mentions in code spans.

```mermaid
flowchart LR
  R[rename a flag or key] --> D[docs still name the old one]
  D --> L[lint: front matter OK]
  L --> U[reader hits the error]
```

## Goals and non-goals

**Why now:** rename-driven rot is the cheapest drift to catch with code, and the doc impact review should spend its
judgment on behavior, not on spelling.

**Success looks like:**

- Lint checks that every project path written in a code span exists.
- A project can declare name vocabularies, each a pattern plus a command that lists the valid names. `check` reports a
  code span that matches a pattern but is not in the list.
- Findings follow the existing lint levels, so changed docs fail and untouched docs warn.
- This repo declares vocabularies for its commands, flags, and config keys.

**Non-goals:**

- Parsing source code to find symbols. The project's command decides what exists.
- Checking prose outside code spans, or links to external sites.
- Checking ADRs. They record history, and old names belong there.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BD[doc] --> BL[lint: front matter, sections]
  end
  subgraph After
    AD[doc code spans]:::new --> AL[lint]
    AP[paths in the repo] --> AL
    AV[vocab commands<br/>from config]:::new --> AL
    AL -->|unknown name| AF[finding]
  end
  classDef new stroke-width:3px
```

Teach lint to read code spans. Paths check against the tree with no setup. Other names check against vocabularies a
project defines in config, each listed by a command the project owns. This repo's vocabularies come from the generator
tool that `generated-docs` adds, which is why this change waits on it.

**Why this way.** It is what rust-analyzer's architecture lint and Swimm's smart tokens do: tie a doc to names, not file
dates, so it fails only when the name breaks. A vocabulary command keeps good-vibes language-agnostic. Guessing which
spans are symbols without a list would flood docs with false findings.

**Why `medium`.** It extends the lint seam with Markdown parsing and command-backed vocabularies, and needs judgment to
keep false positives low across placeholders like `<slug>` and example snippets.
