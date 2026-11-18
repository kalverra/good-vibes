---
id: change-files
title: Change files
type: reference
summary: The proposal front matter fields and the design TODO, parallel group, and effort grammar a change must follow.
tags: [changes, reference]
---

# Change files

A change is one folder under `changes/`. It holds `proposal.md`, `design.md`, the phase handoffs under `handoffs/`, and,
after an orchestrated run, `summary.md`. The [change lifecycle](../concepts/change-lifecycle.md) explains what the files
mean and how a change moves through its statuses. This page states the fields and the grammar the binary parses.

Proposal front matter is strict: an unknown key fails the load. The design TODO is read line by line, so a line that is
not a phase heading, a task, a `Parallel:` line, or an `Effort:` line is prose. `good-vibes check` reports a broken
field or a phase with no tasks.

## Proposal front matter

Every proposal starts with YAML front matter, a blank line, and an H1 title. These are the only keys:

| Field | Type | Written by | Meaning |
|---|---|---|---|
| `slug` | string | `propose` | Change slug; it must match the folder name |
| `status` | string | the flow commands | One of `proposed`, `accepted`, `designed`, `implementing`, `done`, or `rejected` |
| `created` | date | `propose` | Creation date as `YYYY-MM-DD` |
| `accepted_by` | list of strings | `accept` | Names of the people who agreed |
| `accepted_at` | RFC 3339 time | `accept` | When the change was accepted |
| `accepted_in` | URL | `accept` | Optional `http` or `https` link to the review |
| `depends_on` | list of slugs | `propose`, hand | Changes that must finish first |
| `tickets` | list of refs | `propose`, `ticket`, hand | Tracker issues linked to the change |
| `amends` | list of names | `propose`, hand | High-level docs the change may edit |
| `effort` | string | hand | `easy`, `medium`, or `hard` |

A slug is lowercase letters, digits, and single hyphens, never prefixed with a number, and at most 64 characters. The
body carries three sections, in order: `## Context`, `## Goals and non-goals` (a `## Goals` heading is also accepted),
and `## Decision`.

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
`GLOSSARY.md` term (`guard = "entries"`). Adding a glossary term is free; amending `readme` is for changes that alter
the project's top-level overview, positioning, or quickstart. A `proposed` or `rejected` change does not unlock a doc,
even with `flow.require_accept` off: the guard exists to require a person. The rule runs under `--fast` too, so the
pre-commit hook catches a session-style edit. `good-vibes propose <slug> --amends architecture,glossary` writes the
list, and it can be edited by hand at any point. `check` reports an `amends` error for a name that is not a configured
high-level doc.

### `effort`

`effort` rates how hard the whole change is, as a first guess the design replaces once the work is planned:

```yaml
effort: medium
```

The level is `easy`, `medium`, or `hard`. It rates the model reasoning depth and context breadth the work needs, not
human hours or diff size, because `[implement.effort]` uses it to pick worker and reviewer models. The `gv-propose`
skill asks for a one-sentence reason in Decision. Leave the key out to leave the change unrated.

## Design TODO

`design.md` ends with a `## TODO` section. Every `###` heading in it starts a phase, and every task line is a checkbox
under one. Phases run in order, and each phase should leave the repo green. Prose and fences between tasks are ignored.

- A task line starts with `-`, `*`, or `+`, a space, then `[ ]`, `[x]`, or `[X]`, then a space and the text.
- An indented line directly under a task continues it. The parser joins the lines with a space, so a task the Markdown
  formatter wrapped keeps its full text.
- A task outside a phase is an error, and a phase with no tasks is a finding.
- A task whose text starts with `Docs:` is the phase's doc task. `Docs:` alone fails, and `Docs: none` needs a reason in
  parentheses, such as `Docs: none (no behavior change)`. The binary approves that form without an agent turn.

Give each phase one to three vertical tasks. A task is a working slice: behavior and its tests land together. Do not
write standalone "add tests" tasks or split one feature into horizontal layers like types, helpers, wiring, and tests.

A `Docs:` task is optional. Put doc updates in the task that changes the behavior. When doc work spans the whole phase,
end the phase with one `Docs:` task naming the docs it updates.

```markdown
## TODO

### Phase 1: Storage

- [ ] Add the rate_limits migration with its migration test
- [ ] Add the rate limit store and test its window trimming
- [ ] Docs: update docs/reference/schema.md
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

## Effort ratings

Rate the design with an `Effort: <level> (<reason>)` line under `## TODO`, before the first phase. A phase can carry its
own line under its heading, before its tasks. The first word is the level, `easy`, `medium`, or `hard`, and the rest is
the reason:

```markdown
## TODO

Effort: hard (subtle state-machine invariants across resume and lanes)

### Phase 1: Add the rating parser

Effort: easy (follows the existing front-matter parser in one package)

- [ ] ...
```

The level rates the reasoning depth and context breadth an agent needs to implement and review the work, so
`implement.effort` can route it to models that can hold it. It is not human hours, file count, or lines of code:

- `easy` — narrow, pattern-following context. A local, well-specified change that follows an existing pattern in one or
  a few files, with simple verification and no subtle state or cross-package invariants. A fast or mid-tier model
  implements and reviews it reliably.
- `medium` — multi-seam context and moderate design judgment. Coordinates across several packages or interfaces, adds a
  seam or state transition, or weighs trade-offs while holding multiple modules in context. A capable model tracks
  contracts across boundaries.
- `hard` — deep reasoning and broad or subtle context. Ambiguous requirements, concurrency or state machines, security
  or git/worktree invariants, or architectural redesign where a surface fix hides regressions. A frontier reasoning
  model implements and reviews it.

Give a phase its own line whenever its cognitive load or context scope differs from the design, such as an `easy`
mechanical wiring phase inside a `medium` design or a `hard` concurrency phase inside a `medium` design. A phase without
a line inherits the design's rating, and the design replaces the proposal's rating. The `Effort:` line can sit next to
`Parallel:` in either order. An `Effort:` line after the first task is prose, not a rating. `good-vibes check` reports a
level that is not on the scale.
