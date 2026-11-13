---
id: living-docs
title: Living docs
type: concept
summary: docs/ describes the system as it is now and is updated by every change.
tags: [docs, flow]
sources: ["internal/docs/*.go"]
last_verified: 2026-11-13
---

# Living docs

`docs/` is the part of the repo that tells a person or agent how the system works today. It is not a changelog. A change
rewrites the docs it invalidates in the same commit as the code.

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

Two single files sit outside `docs/`: `ARCHITECTURE.md` shows the system as diagrams, and `GLOSSARY.md` fixes the words
the code and docs use. Both are configured under `[docs.high_level.<name>]`, and `good-vibes init` writes each one from
its template when the file is missing. A project can rename one, add another, or turn one off without changing lint.

The architecture doc has four sections: Overview, Code map, Invariants, and Cross-cutting concerns. Each one leads with
a Mermaid diagram, and prose only adds what the diagram cannot carry. Lint requires a diagram in every section and caps
the prose lines per section, so the doc stays a map instead of an essay.

The glossary holds one `##` heading per term. The body is the definition, then an optional `_Avoid:_` line. Adding a
term is free; redefining or removing one needs a change that amends the glossary. Lint checks that terms are unique
ignoring case and that each has a definition.

## Front matter

Every doc starts with YAML front matter: an id, a title, a type, a one-sentence summary, and the date someone last
checked it against the code. The full field list is in
[the front matter reference](../reference/doc-front-matter.md).

## The map

`good-vibes docs index` writes `docs/llms.txt`, a flat map of titles, paths, and summaries grouped by type, with the
high-level docs first under `## High-level`. Agents read it before searching. `good-vibes check` warns when the file no
longer matches the tree, so the map cannot silently drift.

## Staleness

A doc lists the code globs that justify it in `sources`. `good-vibes docs stale` compares the last commit date of those
files with `last_verified` and warns when the code moved on. It never fails a build: a stale doc is a prompt to re-read
it.

## Lint levels

Changed docs are checked harder than existing ones. The defaults are `docs.lint.changed = "error"` and
`docs.lint.existing = "warn"`. A full CI pass uses `good-vibes docs lint --all` to treat every doc as changed.
