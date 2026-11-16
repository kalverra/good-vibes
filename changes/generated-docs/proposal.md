---
slug: generated-docs
status: implementing
created: "2026-11-13"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-13T18:33:40Z"
amends: [architecture]
effort: medium
---

# Check generated doc regions against their generators

## Context

Many reference docs restate facts the code already holds: commands and flags, config keys and defaults, schemas. People
write those by hand, so they drift. In this repo `commands.md` and `config.md` are both about 500 lines, both hand-kept,
and both list things the binary knows: the command tree and the embedded defaults with their comments. A new flag or
config key ships without a row unless someone remembers.

good-vibes has no way to say "this part of a doc comes from a command," so a project cannot get a check that fails when
it falls out of date.

```mermaid
flowchart LR
  CODE[CLI tree, defaults.toml] -.->|person copies by hand| DOC[reference doc tables]
  DOC --> R[readers trust stale rows]
```

## Goals and non-goals

**Why now:** reference docs are where readers want exact facts, and they are the cheapest docs to make correct by
construction.

**Success looks like:**

- A doc can mark a region as generated and name the generator in config.
- One command rewrites every generated region. `check` reruns the generators and fails when a region differs.
- Prose around a region stays hand-written, so a reference doc can explain and still be exact.
- This repo generates its command and config key tables.

**Non-goals:**

- Shipping generators for other languages or frameworks. Each project brings its own command.
- Generating whole docs. Front matter and prose stay human.
- Running generators inside the per-turn verify. They run in `check` and the final verify.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BC[code] -.->|by hand| BD[doc table]
  end
  subgraph After
    AC[code] --> AG[project's generator<br/>command]:::new
    AG --> AR[marked region in doc]:::new
    AK[check]:::new -->|rerun and diff| AR
  end
  classDef new stroke-width:3px
```

Borrow the pattern of Cog and markdown-magic: a pair of comment markers names a region, config maps the region's name to
a command, and good-vibes replaces the region with the command's output. The same machinery in `check` compares instead
of writing. Good-vibes owns the mechanism; the project owns the generator.

**Why this way.** Regions keep the explanation next to the generated table, which a whole-file generator cannot. Running
an argv command keeps good-vibes language-agnostic, the same way ticket fetch commands do. Building generators into
good-vibes would only help Go and cobra projects.

**Why `medium`.** The mechanism is small, but it adds a config table, a marker grammar, and a new `check` rule, and this
repo's generators must turn the cobra tree and the commented defaults into the tables readers rely on today.
