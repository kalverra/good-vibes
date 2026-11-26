---
id: adr-living-docs
title: Living docs and the change archive
type: decision
summary: Add an `internal/docs` package that owns doc types, front matter, lint, list/get, the generated `llms.txt` map, and stale detection.
area: docs
closed: "2026-10-28"
---

# Living docs and the change archive

## Context

`docs/` is the half of good-vibes that keeps a repo understandable after a change lands. Today the binary creates the
docs folders but cannot read them, so an agent can write a doc with a broken type, a missing summary, or sources that no
longer exist and nothing notices. Change folders also never close: there is no `done`, so `changes/` grows forever and
accepted decisions never become ADRs.

Milestone 1 stops at change structure. Three gaps make the flow unusable in a real repo:

- Docs have no schema. Front matter, doc types, and required sections are prose in a skill, not something the binary can
  check.
- Nothing reads the docs tree. There is no way to list docs, pull one section into an agent's context, generate the
  `llms.txt` map, or find docs whose sources changed.
- A finished change has no exit. The plan promises `good-vibes done <slug>`, an ADR in `docs/decisions/`, and an archive
  move, none of which exist.

## Goals and non-goals

Define schemas, front matter linting, and indexing for living documentation in docs/. Non-goals: building a full
documentation generator.

## Decision

Add an `internal/docs` package that owns doc types, front matter, lint, list/get, the generated `llms.txt` map, and
stale detection. Add `good-vibes docs` with `list`, `get`, `lint`, `index`, `stale`, and `template`. Add
`good-vibes done <slug>`, which writes an ADR from the proposal's Why, Problem, and Decision sections, marks the
proposal done, and moves the folder to `changes/archive/`. Wire changed-doc lint and stale warnings into
`good-vibes check`. This repo then uses the flow for its own work, starting with this change.
