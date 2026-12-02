---
id: adr-repo-lenses
title: Let a repo add its own lenses to proposals, designs, and reviews
type: decision
summary: 'Add one concept, a lens: a named concern a repo wants every change to address.'
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - good-vibes.toml
    - internal/change
    - internal/check
    - internal/cli
    - internal/config
    - internal/lens
    - internal/orchestrate
    - internal/templates
    - internal/templates/files
    - internal/templates/files/skills/design
    - internal/templates/files/skills/propose
    - internal/templates/testdata
related:
    - agent-access
    - architecture
    - change-files
    - change-lifecycle
    - commands
    - config
    - git-hooks
    - glossary
    - herdr
    - orchestrated-runs
area: changes
closed: "2026-11-23"
---

# Let a repo add its own lenses to proposals, designs, and reviews

## Context

Some repos have a concern that every change must answer. A service that holds keys needs a threat model. A public API
needs a compatibility story. A data pipeline needs a migration and rollback plan. Today good-vibes has no place to say
"in this repo, every change addresses X."

The pieces that exist each cover one stage, and none of them are tied together:

- The proposal and design templates are embedded in the binary. A repo cannot add a section to them.
- The `gv-*` skills live in `.agents/skills/`, but `good-vibes update` overwrites them. A local edit does not last.
- `AGENTS.md` can ask for a threat model, but nothing checks that a proposal has one, and reviewers may not read it.
- `implement.review_context` adds rules to code reviews, but not to authoring, not to `check`, and it is one flat list
  with no notion of a named concern.

So a person who wants a threat model on every change has to remember to ask for it, at every stage, every time.

```mermaid
flowchart LR
  P[propose: embedded template] --> D[design: embedded template]
  D --> I[implement: review_context]
  AG[AGENTS.md: a request<br/>nobody checks] -.-> P
  AG -.-> D
  SK[edited skills<br/>lost on update] -.-> P
```

## Goals and non-goals

**Why now:** good-vibes is moving into repos with different stakes. The first one with a hard security profile needs
this now, and the fix gets harder once teams start forking skills and templates to get it.

**Success looks like:**

- A repo declares a lens once: a name, the stages it applies to, and a short guidance file.
- `propose` and `design` scaffold a section for each lens, with its guidance as the prompt comment.
- `check` fails a proposal or design whose lens section is missing or still empty.
- Task and final reviewers get each lens's guidance and judge the change against it.
- `good-vibes update` never touches a lens. It lives with the repo's config, not with the managed files.
- A repo with no lenses sees no change.

**Non-goals:**

- Replacing whole templates or skills. A lens adds to the flow; it does not fork it.
- New flow steps, gates, or sign-offs. A lens rides on the existing steps.
- Shipping built-in lenses such as a threat model. Repos write their own; examples can come later.
- Per-change opt-out. If a lens does not fit a change, the section says so in a line.

## Decision

Add one concept, a lens: a named concern a repo wants every change to address. The repo lists its lenses in config, each
pointing at a Markdown guidance file in the repo. Each stage reads the same list.

```mermaid
flowchart LR
  subgraph Before
    BP[propose template] --> BD[design template] --> BR[reviewers]
    BA[AGENTS.md request] -.-> BP
  end
  subgraph After
    L[lens: name, stages,<br/>guidance file]:::new
    L --> AP[propose: scaffold section]:::new
    L --> AD[design: scaffold section]:::new
    L --> AC[check: section filled]:::new
    L --> AR[task and final<br/>reviewers: guidance]:::new
    AP --> AD --> AR
  end
  classDef new stroke-width:3px
```

The guidance file is where the repo's judgment lives: what a good threat model covers here, which assets matter, what a
reviewer should reject. The binary only places it and checks that the section is filled. That keeps the mechanism small
and the policy in a file the repo owns.

**Why this way.** Editing skills or `AGENTS.md` asks the agent to remember and checks nothing. Template overrides fork
the whole template, drift on every upgrade, and still never reach reviewers. A bigger `review_context` covers reviews
only. A lens is one declaration that every stage reads, so authoring, `check`, and review never disagree about what the
repo requires.

**Why `medium` complexity.** It threads one new config shape through three seams: templates, `check`, and the run's
reviewer prompts. Each must treat a repo with no lenses exactly as today.

**Why `low` risk.** It is opt-in. A wrong scaffold or a missed section fails loudly in `check`, and prompt rendering is
unit tested. Nothing touches git, runs, or persistent state.

**Why amend `architecture`.** A lens is a new cross-cutting concern: one config entry that shapes templates, checks, and
reviews. The architecture doc should show where it enters each stage.

## Overview

A repo now declares a lens once in config and points it at a Markdown guidance file. One loader feeds every stage, so
the scaffold, `check`, the three reviewer prompts, and the ADR cannot disagree.

```mermaid
flowchart LR
  CFG["config: lenses table<br/>title, guidance, stages"] --> LOAD[lens.Load]
  FILE["repo-owned guidance file"] --> LOAD
  LOAD -->|proposal| P["propose: section after Decision"]
  LOAD -->|design| D["design: section before TODO"]
  LOAD -->|"proposed, accepted, designed"| K[check: section must hold prose]
  LOAD -->|review| R["reviewer, handoff-reviewer,<br/>final reviewer: Lens block in .Context"]
  P --> ADR["done: extra proposal<br/>sections kept in the ADR"]
```

## Consequences

- **Easier:** one declaration covers authoring, checking, and review. A repo states a concern once and every stage reads
  the same list, so they cannot drift apart.
- **Easier:** `propose` and `design` place the section and its guidance, so an author no longer has to remember the
  repo's extra question at each stage.
- **Easier:** `check` catches an unfilled lens section while the document is still being written, instead of a reviewer
  finding it later.
- **Easier:** a lens lives with repo config and a repo file, so `good-vibes update` cannot overwrite it, and a repo with
  no lenses sees byte-identical output.
- **Harder:** `check` can only see prose. A one-line "Not relevant: why" satisfies it, so whether a threat model is any
  good still rests on the author and the reviewer, not the gate.
- **Harder:** review guidance copies into every reviewer prompt at run start, so long guidance costs tokens on every
  run.
- **Harder:** lens titles share a namespace with every flow-owned heading. A repo cannot use `Reviews`, `Overview`, or a
  close-out heading, and must rename a lens if a later release takes its title.
- **Harder:** every extra proposal section now reaches the ADR, so a section an author meant as scratch becomes part of
  the durable record.
- **Revisit:** status gating means a lens added after a change passed its stage is never enforced on that change. That
  is deliberate, but a repo cannot tighten an in-flight change.
- **Revisit:** whether the ADR should keep every extra proposal section or only the configured lens sections.

## Alternatives considered

- **A `lenses/` folder discovered by convention.** A folder name carries no title or stage list, and it adds a second
  place repo settings come from. Config already layers and validates.
- **Forking the proposal/design templates or the `gv-*` skills.** Overrides drift on every upgrade, `update` overwrites
  skills, and neither reaches `check` or the reviewers.
- **A request in `AGENTS.md`.** It asks the agent to remember and verifies nothing, so the section may simply be absent.
- **Extending `implement.review_context`.** It covers reviews only, is one flat list with no named concern, and adds
  neither a scaffold nor a finding.
- **A separate `.Lenses` template field.** Every reviewer override would need a new rule. Riding inside `.Context`
  reuses the override guard that already exists.
- **Checking lens sections at every status.** Adding a lens would fail every open change and every design a run owns.
- **A per-change opt-out in metadata.** The proposal rejected it: the section itself says "Not relevant: why" in a line,
  so no extra switch is needed.

## Implementation notes

- The plan under-counted the headings a lens title could collide with. It named the built-in proposal and design
  sections; the final gate found that `Reviews`, the `Goals` alias, and every close-out heading (`Overview` through
  `Follow-ups`, plus `Docs checked`) could also collide, and that two lenses could share one title. Config now rejects
  all flow-owned headings and duplicate titles. A config test builds a lens for every proposal, design, and close-out
  heading, so the repeated list cannot fall behind the section constants.
- `design` loads lenses only when it scaffolds. Confirming an existing design still succeeds with a broken guidance
  file; `check` is the one place that reports it. That keeps one source of truth, but a repo can confirm a design it
  cannot check.
- The reviewer block lives inside `.Context`, so it appears on a reviewer's first turn only. A resumed turn does not
  repeat the guidance, matching how `review_context` already behaves.
- `lens.Load` rejects guidance that holds `-->`, since it would end the scaffold's comment early. That also means
  guidance cannot hold an HTML comment.
- Guidance paths may be project-relative, `~/`, or absolute, so a shared guidance file can live outside the repo and
  travel with the machine rather than the repo.
- The ADR copy is config-free and stage-free: `done` reads the proposal body, so any extra `##` section survives whether
  or not a lens wrote it. A hand-written section whose heading matches a close-out section still renders twice, because
  nothing dedupes against close-out names; config now guards only lens titles.
- `check` treats an unclosed HTML comment as running to the end of the section, so an author who opens a comment and
  never closes it can hide prose from the lens check.

## Follow-ups

- Ship an example lens, such as a threat model, under `docs/lenses/` or in the starter docs so a repo has a model to
  copy. The proposal left examples for later.
- Decide whether `done` should skip or dedupe extra proposal sections whose heading matches a close-out section, with a
  test for the chosen behavior.
- Give guidance a size signal: a `check` warning or a config note when a guidance file is long enough to bloat every
  reviewer prompt.
- Decide whether a lens added mid-flight should apply to changes already past its stage, or whether repos need a `check`
  mode that enforces every stage.
- Load lenses on the `design` confirm path too, so a broken guidance file fails at confirmation rather than only at
  `check`.
- Consider repeating the lens block on resumed reviewer turns, or naming lenses in the resume prompt, if reviewers miss
  guidance they saw only on turn one.

## Docs checked

- docs/guides/agent-access.md — still true: the `Next:` hint and stub flow are unchanged, and the new skill line only
  asks the agent to fill lens sections. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: hooks still run `check`, and a `lens` finding is one more check result.
  (claude@claude-sonnet-5-5)
- docs/reference/commands.md — updated
