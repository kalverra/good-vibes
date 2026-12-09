---
id: living-docs
title: Living docs
type: concept
summary: docs/ describes the system as it is now and is updated by every change.
tags: [docs, flow]
related: [doc-front-matter]
covers:
  - internal/docs
  - internal/frontmatter
  - tools/docgen
---

# Living docs

`docs/` is the part of the repo that tells a person or agent how the system works today. It is not a changelog. A change
rewrites the docs it invalidates in the same commit as the code.

## Readers

- **People** read the README, guides, and runbooks to use and operate the system.
- **Planners** read the high-level docs, concepts, reference docs, and ADRs to write proposals and designs.

Workers rarely read docs: the planner distills what they need into the design, and the binary adds the handoffs and
checks to their prompt. A doc that neither reader needs is a pruning candidate.

## Overview

```mermaid
flowchart LR
  CODE[Code and decisions] --> DOCS[docs/]
  DOCS --> T[Concepts, guides,<br/>runbooks, reference]
  DOCS --> A[ADRs]
  LINT[Lint, names, fences] --> DOCS
  DOCS --> MAP[llms.txt maps]
```

## How to write them

The `gv-docs` skill owns the writing rules: what a doc says that code cannot, when to generate a fact, how code samples
and code-span names stay true, and how docs differ from code comments and ADRs. Run `good-vibes guide docs` to read it.
This page explains how the pieces around those rules fit together. The
[front matter reference](../reference/doc-front-matter.md) owns every field and lint rule.

Lint is the cheap half of each rule. It catches the common failure, and a writer judges the rest. A doc that trips its
doc budget has two fixes: make it true, or give it a
[`budget` override](../reference/doc-front-matter.md#budget-overrides)
with a reason when it genuinely needs the room. The override lifts a number, never the judgment.

## Structure

The default split follows [Diátaxis](https://diataxis.fr):

- `concepts/` explains how a part of the system works and why
- `guides/` walks a reader through a task
- `runbooks/` holds operating procedures, including rollback
- `reference/` states exact behavior: flags, fields, defaults
- `decisions/` holds one ADR per significant decision

Doc types are configuration. A project can rename a folder, add a type, and require sections per type. See
[the config reference](../reference/config.md).

## High-level docs

Three single files sit outside `docs/`: `README.md` is the Diátaxis front door, `ARCHITECTURE.md` shows the system as
diagrams, and `GLOSSARY.md` fixes the words the code and docs use. All three are configured under
`[docs.high_level.<name>]`, and a project can rename, add, or turn one off without a lint change.

Each is guarded: a change edits one only when its accepted proposal lists it in `amends`. A doc written from a template
is a [starter doc](../../GLOSSARY.md#starter-doc), which the guard skips until a filled copy is committed. The README
has no front matter, so GitHub shows no metadata table, and it routes readers into `docs/` instead of repeating it. The
architecture doc leads each section with a Mermaid diagram, and lint caps its prose so it stays a map. The glossary
holds one `##` heading per term.

Any other top-level Markdown file outside `docs/` raises a `root-doc` finding unless it is a standard repository
meta-file, matches `docs.lint.root_doc_ignore`, or is registered under `[docs.high_level]`.

## Front matter and coverage

Every doc under `docs/` starts with YAML front matter: an id, a title, a type, and a one-sentence summary. High-level
docs may omit it. `good-vibes docs adopt` adds a header to docs that lack one.

`covers` names the code a doc describes: plain project-relative paths, files or directories, with no globs. A directory
covers everything under it. Three things run on it:

- **Impact.** A diff that touches a covered path puts the doc on the [impact list](#doc-impact).
- **Overlap.** `covers-overlap` flags non-decision docs with identical or nested entries, so one topic keeps one home.
  Cross-type overlaps, such as a concept and a reference doc, stay quiet when either links the other in `related`.
- **Lookup.** `good-vibes docs for <path...>` returns the living docs whose `covers` overlap a path, and the ADRs
  matched by `touched`, transitive `related` ids, or git history.

A path a change deletes fails lint until the doc that covers it drops the entry, even when the change did not edit the
doc. Decision docs never use `covers`. They carry `touched` for historical paths and `related` for ids that outlive
retired docs.

## The map

`good-vibes docs index` writes `docs/llms.txt`, a derived file that is a flat map of titles, paths, and summaries
grouped by type, with the high-level docs first. A type with `own_map = true` gets its own `<dir>/llms.txt`, and the
main map holds one link to it. ADRs use this, so history does not bury the living docs. Decision lists sort newest first
by `closed` date.

When `good-vibes.toml` declares `[docs.areas.<name>]`, the ADR map has two levels. `docs/decisions/llms.txt` lists one
line per area with its summary and live count, and each `docs/decisions/areas/<area>.txt` lists that area's ADRs, live
ones first and replaced ones after. An ADR with no area goes in `areas/unsorted.txt`. The top map grows with the number
of areas, not ADRs, so a reader opens a small map and then one area. With no declared areas the map stays flat.

`good-vibes check` warns for each map that no longer matches the tree, and `good-vibes fix` rewrites them, including
removing the map of a deleted area.

## Generated regions

Some facts are mechanical: the command table, the config keys, an API surface. A generated region keeps that text
produced by code instead of copied by hand. Two HTML comments mark the span, and the name matches a
`[docs.generated.<name>]` table whose `run` argv prints the body. A doc can declare its whole body generated with
`generated: true`. A Go example test can also feed a region, through `docgen example`, so the sample a reader copies is
the one `go test` runs.

`good-vibes docs generate` rewrites stale bodies, and `--check` reports drift. The full `good-vibes check` reports drift
as an error, because a region has one right answer; `check --fast` skips it since a generator may compile code. A table
of three or more names from one configured vocabulary is a `hand-table` finding: make it a region. The skill owns the
marker syntax and the native tools that print each kind of fact, and the [config reference](../reference/config.md#keys)
owns the `docs.generated` keys.

## Code fences

A `[docs.fences.<lang>]` table turns on a fence check for one fence language: the full `good-vibes check` runs each
unique sample through the command, and `check --fast` skips it. A fence in a generated region or an ADR never runs, and
a `good-vibes:unchecked` marker with a reason opts one sample out. The skill owns the how-to, and
[the front matter reference](../reference/doc-front-matter.md#markers) shows the marker.

## Doc impact

A doc is the system as it is now, so the question is whether the current diff makes it wrong, not when someone last read
it.

- **In a run**, the docs pass gets the impact list every round: the docs whose `covers` hold a changed path and that the
  diff did not edit. It opens each one and writes a doc verdict, `still true: <why>` or
  `stale: <what is wrong and the fix>`, under `## Docs checked`. A stale doc becomes a `[Docs]` finding and starts a fix
  round; once the worker edits it, the doc drops off the next list. An added or raised budget override is a `[Docs]`
  finding too, unless its reason holds. Docs with no `covers` entry fall back to the docs map and the list of docs the
  run touched.
- **In a session**, run `good-vibes docs impact --base <change base>` before the close-out. Open each listed doc, update
  the ones the change made wrong, and record each verdict under `Docs checked` as `updated` or `still true: <why>`.

ADRs under `decisions/` are history. A change adds a new one and never edits an old one to match current behavior.

## Pruning

Docs accumulate duplication, local code-retelling, and stray root files. Run a whole-tree audit with the `gv-docs-prune`
skill (`good-vibes guide docs-prune`), inside a normal change so every edit and deletion is reviewed. Apply the reader
test: name the person or planner who needs each doc, and delete one with no reader or move its facts into code comments.
Wire each `hand-reference` finding to a generator or record a `handwritten` reason, resolve `covers-overlap` and
`root-doc`, replace restated rules with links, and drop stale `budget` overrides. The high-level doc guards still apply.

## Coverage

`good-vibes docs coverage` finds the other half of the map: code directories that no `covers` entry reaches. The docs
root, the change folder, hidden folders, and `docs.coverage.ignore` globs are skipped. The report is advice, not a gate.
Map the packages worth a doc first and leave the rest. See
[the config reference](../reference/config.md#coverage-report).

## Lint levels

Changed docs are checked harder than existing ones: `docs.lint.changed = "error"` and `docs.lint.existing = "warn"` by
default. `docs.lint.covers_overlap` and `docs.lint.root_docs` default to `"warn"` and accept `"off"`, `"warn"`, or
`"error"`. A full CI pass uses `good-vibes docs lint --all` to treat every doc as changed.

Lint follows a `file.md#fragment` link into the target's headings and reports a fragment no heading produces. The
finding is always a warning in a decision doc, and a non-heading anchor is linked without the fragment. The
[front matter reference](../reference/doc-front-matter.md#lint-rules) lists the rule.
