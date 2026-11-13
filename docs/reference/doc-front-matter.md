---
id: doc-front-matter
title: Doc front matter
type: reference
summary: The fields, doc types, and lint rules for files under docs/.
tags: [docs]
sources: ["internal/docs/*.go", "internal/config/defaults.toml"]
last_verified: 2026-11-13
---

# Doc front matter

Every Markdown file under `docs/` starts with YAML front matter. Keys are strict: an unknown key fails to load, so a
typo cannot hide. A blank line separates the closing `---` from the body; the templates and `good-vibes done` write one,
and the Markdown linter requires it.

## Fields

| Field | Type | Required | Meaning |
|---|---|---|---|
| `id` | string | yes | Stable identifier used by `docs get` and `related` |
| `title` | string | yes | Human title |
| `type` | string | yes | One of the configured doc types |
| `summary` | string | yes | One sentence, used in `llms.txt` and `docs list` |
| `tags` | list of strings | no | Free-form labels for `docs list --tag` |
| `related` | list of strings | no | Ids of related docs; each must resolve |
| `sources` | list of globs | no | Project-relative files that justify the doc |
| `last_verified` | date (`YYYY-MM-DD`) | no | When someone last checked the doc against the code |

```yaml
---
id: change-lifecycle
title: Change lifecycle
type: concept
summary: A change moves from a proposal through a design and a close-out to an ADR, the only record it leaves.
tags: [flow, changes]
sources: ["internal/change/*.go"]
last_verified: 2026-10-28
---
```

## Doc types

Types live in `good-vibes.toml`. The defaults follow Diátaxis:

| Type | Folder | Required sections |
|---|---|---|
| `concept` | `concepts/` | none |
| `guide` | `guides/` | none |
| `runbook` | `runbooks/` | Purpose, Preconditions, Steps, Rollback, Verify |
| `reference` | `reference/` | none |
| `decision` | `decisions/` | Context, Goals and non-goals, Decision |

A type also names an embedded `template`, which `good-vibes docs template <type>` prints.

## High-level docs

Two docs are single files outside `docs.root`: the architecture doc at `ARCHITECTURE.md` and the glossary at
`GLOSSARY.md`. A project can rename them, turn one off, or add another with `[docs.high_level.<name>]`. The table name is
also the doc's type, so the same front matter rules apply:

```yaml
---
id: architecture
title: Architecture
type: architecture
summary: The system's parts, their boundaries, and the rules that hold across them.
last_verified: 2026-11-13
---
```

A high-level doc skips the folder rule, because its path is the file itself. Lint checks the shape from its config
table: every `required_sections` heading exists, every `diagram_sections` section holds at least one fenced `mermaid`
block, and no section exceeds `max_prose_lines` non-blank lines outside code fences. A missing file is not a finding; a
`path = ""` turns the doc off.

With `guard = "entries"`, as the glossary uses, the file is one `##` heading per term. The body is the definition, then
an optional avoid line:

```markdown
## Run

One orchestrated execution of a change's TODO in its own worktree.

_Avoid:_ job, session
```

Lint checks that terms are unique ignoring case and that each has a definition. A guard also decides which edits need an
accepted change that amends the doc. See [configuration](config.md#high-level-docs) for the table keys.

## Lint rules

`good-vibes docs lint` checks:

- required front matter fields are present
- `type` is configured and the doc lives in that type's folder
- `last_verified`, when present, is a real date
- every required section for the type exists
- ids are unique
- every `related` id resolves
- every `sources` pattern is relative, stays inside the project, and matches at least one file

For a high-level doc, the folder rule is replaced by its configured path, and the diagram, prose, and entries rules
above apply too.

Severity comes from the config. Changed files use `docs.lint.changed` and everything else uses `docs.lint.existing`.
Both accept `off`, `warn`, or `error`.

## Staleness

`good-vibes docs stale` expands each doc's `sources` and asks git for the newest commit date across them. When that date
is after `last_verified`, the doc is reported as stale. Stale warnings never fail a build.
