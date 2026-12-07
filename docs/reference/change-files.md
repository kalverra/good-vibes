---
id: change-files
title: Change files
type: reference
summary: The proposal front matter fields and the design TODO, parallel group, and complexity/risk grammar a change must follow.
tags: [changes, reference]
---

# Change files

A change is one folder under `changes/`. It holds `proposal.md`, `design.md`, the phase handoffs under `handoffs/`, and,
after an orchestrated run, `summary.md`. The [change lifecycle](../concepts/change-lifecycle.md) explains what the files
mean and how a change moves through its statuses. This page states the fields and the grammar the binary parses.

Proposal front matter is strict: an unknown key fails the load. The design TODO is read line by line, so a line that is
not a phase heading, a task, a `Parallel:` line, a `Complexity:` line, or a `Risk:` line is prose. `good-vibes check`
reports a broken field or a phase with no tasks.

## Proposal front matter

Every proposal starts with YAML front matter, a blank line, and an H1 title. These are the only keys:

| Field | Type | Written by | Meaning |
|---|---|---|---|
| `slug` | string | `propose` | Change slug; it must match the folder name |
| `status` | string | the flow commands | One of `proposed`, `accepted`, `designed`, `implementing`, `done`, or `rejected` |
| `created` | date | `propose` | Creation date as `YYYY-MM-DD` |
| `summary` | string | hand | Optional ADR summary; overrides the Decision section's first sentence |
| `accepted_by` | list of strings | `accept` | Names of the people who agreed |
| `accepted_at` | RFC 3339 time | `accept` | When the change was accepted |
| `accepted_in` | URL | `accept` | Optional `http` or `https` link to the review |
| `depends_on` | list of slugs | `propose`, hand | Changes that must finish first |
| `tickets` | list of refs | `propose`, `ticket`, hand | Tracker issues linked to the change |
| `amends` | list of names | `propose`, hand | High-level docs the change may edit |
| `area` | string | `propose`, hand | Declared `docs.areas` name the ADR belongs to |
| `replaces` | list of slugs | `propose`, hand | Closed changes whose ADRs this one supersedes |
| `breaking` | string | `propose`, hand | One sentence naming the user-visible break and what to do |
| `complexity` | string | hand | `low`, `medium`, or `high` |
| `risk` | string | hand | `low`, `medium`, or `high` |

A slug is lowercase letters, digits, and single hyphens, never prefixed with a number, and at most 64 characters. The
body carries three sections, in order: `## Context`, `## Goals and non-goals` (a `## Goals` heading is also accepted),
and `## Decision`.

A proposal section's scaffold comment, and the design's Key decisions comment, are a plain question and a one-line
example written for the person answering it. A comment is guidance only: it never counts as prose, and `done` drops it
from the ADR. A section must hold text outside its comment. `good-vibes check` reports an `unfilled` error naming each
proposal or design section that still holds only the scaffold's comment, such as
`"## Context" holds only its guidance comment`. A missing section is a separate `missing` finding, and an unclosed
comment runs to the end of its section. `accept`, `design`, and `implement` also refuse an unfilled proposal or design
and name the sections to fill; see the [commands reference](commands.md).

A repo can configure [lenses](config.md#lenses) that add sections after the three standard ones. `propose` writes every
proposal-stage lens after `## Decision`, in name order, and `design` writes every design-stage lens after `## Risks` and
before `## TODO`. Each section is a heading from the lens's `title` and an HTML comment holding its guidance file:

```markdown
## Threat model

<!-- Name each attacker and what they can reach. -->
```

Replace the comment with the answer. Guidance must not contain `-->`, because that would end the comment; the loader
fails on such a file, so `propose` and `design` stop before writing.

### `summary`

`summary` is optional. When set, `good-vibes done` uses it as the ADR summary ahead of the `## Decision` section's first
sentence:

```yaml
summary: Give each API client its own rate limit.
```

Leave it out to use the Decision section's first sentence. `good-vibes check` applies the same rules docs lint applies
to a doc summary: one plain sentence, no code fence or second line, no trailing colon or list marker, and no more than
`docs.lint.summary_max` characters. It warns under `docs.lint.summary_min` characters. A summary that fails the sentence
rule falls back to the title when the ADR renders, so write it in the proposal where a person can see it.

### `breaking`

`breaking` marks a change that breaks something a user depends on, and says what a user must do about it. A set value
means breaking; leave the key out for a change that is not. `good-vibes done` copies it into the ADR, and release notes
list the ADR under Breaking:

```yaml
breaking: Rename [review] to [reviews] in good-vibes.toml, or run good-vibes update.
```

Write one sentence naming the break and the fix. `good-vibes check` applies the same rules docs lint applies to a doc
summary: one plain sentence, no code fence or second line, no trailing colon or list marker, and no more than
`docs.lint.summary_max` characters. `good-vibes propose <slug> --breaking "..."` writes the key.

### `depends_on`

`depends_on` lists the changes that must reach `done` before this one starts. Entries keep their order, and the list can
be edited by hand at any point:

```yaml
depends_on: [usage-rollup, rate-limit-api]
```

`good-vibes check` reports a `depends` error for an invalid slug, a duplicate, a change that depends on itself, a
missing or rejected change, and a cycle such as `a -> b -> a`. An open dependency that resolves is waiting, not a
finding.

`good-vibes implement` refuses a change with an unmet dependency before the start screen, a resume picker, a session, or
an orchestrated run begins. The error names each dependency and its state, such as `a (designed)`, and points at
`depends_on` as the override. A dependency is met when it reaches `done` or `good-vibes done` writes its ADR. The gate
reads the main checkout, not a run worktree, so closing a dependency on main unblocks a resume even though the worktree
still holds the old copy. `--print` never stops: it adds a `waits on: a (designed)` line to the plan and writes nothing.

### `tickets`

Each entry is `<system>:<key>`. The system is a lowercase name such as `jira` or `linear`; the key starts with a letter
or digit and uses letters, digits, and `-_.:/+#`, so it is safe to pass to a fetcher.

```yaml
tickets: [jira:PLAT-123, linear:ENG-1]
```

`good-vibes propose <slug> --ticket jira:PLAT-123` writes the list, and `good-vibes ticket <slug> --add` / `--remove`
edits it. The command validates and de-duplicates the list, and refuses to remove a link that is not there. The list can
also be edited by hand at any point.

`good-vibes check` reports a `tickets` error for a malformed reference and warns when a linked system has no fetch
command. `good-vibes status <slug>` prints the links. `good-vibes ticket <slug>` fetches each linked ticket's context
and prints it under a `## <ref>` heading; a failed fetch prints in place and still exits 0. `propose`, `status`, and
`check` never fetch a ticket.

### `amends`

`amends` declares the high-level docs the change may edit. The names are the configured `[docs.high_level.<name>]`
tables: `readme`, `architecture`, and `glossary` by default:

```yaml
amends: [readme, architecture, glossary]
```

The list is how a person accepts an edit to a guarded page. `good-vibes check` fails an edit to `README.md` or
`ARCHITECTURE.md` (`guard = "file"`) that no accepted change amends, and the same for a change to or removal of a
`GLOSSARY.md` term (`guard = "entries"`). A [starter doc](config.md#high-level-docs) is the exception: while the
committed copy is missing or still matches the template `init` rendered, the guard skips it, so the first real fill
needs no `amends`. Once a filled copy is committed, the guard applies to every edit. Adding a glossary term is free;
amending `readme` is for changes that alter the project's top-level overview, positioning, or quickstart. A `proposed`
or `rejected` change does not unlock a doc, even with `flow.require_accept` off: the guard exists to require a person.
The rule runs under `--fast` too, so the pre-commit hook catches a session-style edit.
`good-vibes propose <slug> --amends architecture,glossary` writes the list, and it can be edited by hand at any point.
`check` reports an `amends` error for a name that is not a configured high-level doc.

### `area`

`area` names the [ADR area](config.md#adr-areas) the ADR joins when the change closes:

```yaml
area: hedr
```

The value must be a declared `[docs.areas.<name>]` table. When a repo declares no areas, the key is optional and unused.
Once it declares any, `good-vibes check` fails an active proposal with a missing or undeclared area. `good-vibes done`
also fails a missing area, with an `area` check that `--force` skips, so an orchestrated close never silently writes an
unsorted ADR. `good-vibes propose <slug> --area hedr` writes the key.

### `replaces`

`replaces` lists the closed changes whose ADRs this change supersedes:

```yaml
replaces: [herdr-panel, herdr-layout]
```

Each entry is a change slug whose ADR is already in the decisions folder. `good-vibes check` reports a `replaces` error
for an invalid slug, a duplicate, the change itself, or a slug with no ADR. The ADR stores the resolved ids instead,
such as `replaces: [adr-herdr-panel]`, so a reader resolves them without knowing the slug rule. An ADR is live while no
other ADR lists it in `replaces`; the binary computes that from the docs tree and never edits the old ADR.
`good-vibes propose <slug> --replaces herdr-panel,herdr-layout` writes the list.

### `complexity` and `risk`

`complexity` and `risk` give an initial change-level guess before the design rates each phase:

```yaml
complexity: medium
risk: low
```

Both axes use `low`, `medium`, or `high`. `complexity` rates agent failure modes and reasoning depth so
`implement.complexity` can pick the worker and round budget. `risk` rates blast radius and verification coverage so
`implement.risk` can pick reviewers, review cadence, and final-gate overrides. The `gv-propose` skill asks for a
one-sentence reason per axis in Decision. Leave either key out to leave that axis unrated.

## Design sections

Every design opens with `## Key decisions`, then `## Context`, `## Approach`, `## Verification`, and `## Risks`, and
ends with `## TODO`. Each section except TODO needs text outside its guidance comment; `good-vibes check` reports an
`unfilled` error naming any that still holds only the comment, and a missing section is a separate `missing` finding.

`## Key decisions` holds the choices a person makes before an agent plans the work. The template's comment asks three
questions, and the guided flow writes one paragraph per answer:

```markdown
## Key decisions

**Approach:** A token bucket keyed by client id, because a fixed window lets bursts through at the boundary.

**Touches:** The API middleware and the config; the response shape stays the same.

**Done when:** A noisy client is throttled while its neighbor stays under the limit.
```

The labels are a convention for the guided flow, not a grammar rule: any prose in the section, with or without labels,
counts as filled. An agent fills the section only when it is empty and says so in its reply. A design-stage
[lens](config.md#lenses) adds its section after `## Risks` and before `## TODO`, as described above.

## Design TODO

`design.md` ends with a `## TODO` section. Every `###` heading in it starts a phase, and every task line is a checkbox
under one. Phases run in order, and each phase should leave the repo green. Prose and fences between tasks are ignored.
A TODO that still holds the scaffold's starter phase name or task text (`Name the first phase`,
`Describe the first task`) is unfilled. `good-vibes check` reports it as an `unfilled` error, and `design` and
`implement` refuse it; see the [commands reference](commands.md).

- A task line starts with `-`, `*`, or `+`, a space, then `[ ]`, `[x]`, or `[X]`, then a space and the text.
- An indented line directly under a task continues it. The parser joins the lines with a space, so a task the Markdown
  formatter wrapped keeps its full text.
- A task outside a phase is an error, and a phase with no tasks is a finding.
- A task whose text starts with `Docs:` is the phase's doc task. `Docs:` alone fails, and `Docs: none` needs a reason in
  parentheses, such as `Docs: none (no behavior change)`. The binary approves that form without an agent turn.

Give each phase one to three vertical tasks. A task is a working slice: behavior and its tests land together. Do not
write standalone "add tests" tasks or split one feature into horizontal layers like types, helpers, wiring, and tests.

A `Docs:` task is optional. Put doc updates in the task that changes the behavior, including glossary and architecture
edits. Add a separate `Docs:` task only when the rewrite is large enough to need its own session, such as restructuring
a concept doc.

```markdown
## TODO

### Phase 1: Storage

- [ ] Add the rate_limits migration with its migration test and update docs/reference/schema.md
- [ ] Add the rate limit store and test its window trimming

### Phase 2: Rework the storage concept doc

- [ ] Docs: restructure docs/concepts/storage.md around the new store
```

`good-vibes check` enforces this grammar, and `good-vibes done` refuses to close a change while any task is unchecked
unless `--force` is passed.

## Parallel groups

A phase joins a parallel group with a `Parallel: <name>` line directly under its heading, before its tasks. Use the same
name on every phase in the group:

```markdown
### Phase 3: Add the export command

Parallel: surfaces

- [ ] ...

### Phase 4: Add the dashboard panel

Parallel: surfaces

- [ ] ...
```

A group marks phases that depend only on the work before the group, not on each other. `good-vibes check` enforces two
rules:

- A group needs at least two phases.
- A group's phases must be next to each other in the TODO. Reusing a name for a second run of phases breaks this rule;
  give each group its own name.

Only a line before the phase's first task marks a group. A TODO without `Parallel:` lines reads as it always did: every
phase runs in order.

## Complexity and risk ratings

Rate each phase under its heading, before its first task, with `Complexity: <level> (<reason>)` and
`Risk: <level> (<reason>)`. The first word is `low`, `medium`, or `high`, and the rest is the reason:

```markdown
## TODO

### Phase 1: Add the rating parser

Complexity: low (follows the existing front-matter parser in one package)

Risk: low (unit-tested parser with no persistent state or external I/O)

- [ ] ...
```

Put a blank line between the two rating lines. The Markdown formatter reflows adjacent paragraphs, and a joined line is
no longer a rating line.

Design-level `Complexity:` or `Risk:` lines before Phase 1 are rejected by `good-vibes check`. Each phase keeps its own
ratings (unrated phases do not inherit from the design). The change's overall rating on each axis is the maximum across
its phases, falling back to the proposal key only when no phase rates that axis.

- **Complexity** measures how likely an agent is to fail without strong reasoning:
  - `low` — pattern-following or mechanical wiring in one or a few files with clear specs.
  - `medium` — multi-seam coordination across packages, new interfaces, or moderate design judgment.
  - `high` — subtle invariants, concurrency, state machines, git/worktree mechanics, or ambiguous requirements.
- **Risk** measures blast radius and automated verification coverage:
  - `low` — local change well covered by fast automated tests and linters.
  - `medium` — cross-module behavior, config/schema changes, or partial automated coverage.
  - `high` — data loss, security, external integration, or behavior automated checks cannot fully prove.

`Complexity:` and `Risk:` lines can sit next to `Parallel:` in any order. A rating line after a phase's first task is
prose, not a rating. `good-vibes check` reports a level that is not on the scale.
