---
id: adr-readme-doc-checks
title: Run standard doc checks on README.md
type: decision
summary: Run the standard doc checks on README.md and guard it like the other high-level docs.
area: docs
closed: "2026-11-18"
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

## Consequences

**What got easier:**

- `README.md` is now checked automatically for dead paths, stale vocabulary names, broken or unmarked fences,
  hand-written vocabulary tables, and drifted generated regions during `good-vibes check` and `good-vibes docs`
  commands.
- Unintended edits to `README.md` during routine feature work are blocked by default (`guard = "file"`).
- Reusing `scanHighLevel`, `GuardOnDisk`, and `init`'s empty-template skip avoided a parallel guard or scanner path.

**What got harder:**

- Any edit to `README.md` now requires an accepted proposal that lists `readme` in `amends`, or an explicit config
  opt-out (`docs.high_level.readme.guard = "off"`).
- Tests or workflows that modify `README.md` under default config must declare `amends: [readme]` in an accepted change
  or disable the guard.

**What we would revisit:**

- If projects want `README.md` listed in `docs/llms.txt` or `good-vibes docs list` without adding YAML front matter, we
  would need a fallback summary or opt-in metadata rather than skipping `NoFrontMatter` docs.

## Alternatives considered

- **Require YAML front matter on `README.md`:** Rejected because GitHub renders leading YAML front matter as a table at
  the top of the repository home page.
- **Enforce fixed section headings:** Rejected because projects structure landing pages differently; `required_sections`
  and `diagram_sections` stay empty by default.
- **Create or overwrite `README.md` during `good-vibes init`:** Rejected because most repositories already have a
  README; leaving `template` empty lets `init` skip it.
- **Build a separate README checker and guard:** Rejected because extending high-level doc loading with optional front
  matter (`LoadHighLevel`) reuses the existing guard, body checks, and 1-based line reporting.

## Implementation notes

- Updating the generated `AGENTS.md` block in templates also required updating `TestInitCreatesProject` alongside the
  template golden files.
- `proposal.md` originally lacked `readme` in `amends` and had to be updated once the default `readme` file guard became
  active.
- Front-matter-free high-level docs skip front-matter checks (`id`, `title`, `type`, `summary`, `related`, `covers`) and
  are excluded from `docs/llms.txt` and `good-vibes docs list`.
- Projects can disable only the edit guard with `docs.high_level.readme.guard = "off"`, or disable README scanning
  entirely with `docs.high_level.readme.path = ""`.

## Follow-ups

None.

## Docs checked

- docs/concepts/change-lifecycle.md — still true: describes `amends` as declaring the high-level docs an accepted change
  may edit and defers the default high-level doc list to `docs/reference/change-files.md`. (agy@gemini-4-argon-high)
- docs/guides/agent-access.md — still true: covers how `good-vibes guide` and `good-vibes skills install` deliver the
  embedded `AGENTS.md` and `gv-*` skill templates without hardcoding the high-level doc names. (agy@gemini-4-argon-high)
- docs/guides/git-hooks.md — still true: describes hook snippets and `check --fast` versus full `check` behavior, which
  continues to run high-level guards and doc lint on commit. (agy@gemini-4-argon-high)
- docs/reference/commands.md — still true: documents `init` writing missing high-level docs from their `template`
  (`ARCHITECTURE.md` and `GLOSSARY.md` by default since `readme` has an empty `template`), `check` enforcing
  `high-level` guards, and `docs list` printing docs with `id`, `path`, and `summary`. (agy@gemini-4-argon-high)
