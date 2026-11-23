---
slug: repo-lenses
status: implementing
created: "2026-11-23"
accepted_by:
    - adam
accepted_at: "2026-11-23T19:27:30Z"
amends:
    - architecture
complexity: medium
risk: low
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

Add one concept, a lens: a named concern a repo wants every change to address. The repo lists its lenses in config,
each pointing at a Markdown guidance file in the repo. Each stage reads the same list.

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
