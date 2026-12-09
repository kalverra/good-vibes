---
id: doc-front-matter
title: Doc front matter
type: reference
summary: The fields, doc types, and lint rules for files under docs/.
tags: [docs]
related: [living-docs]
covers:
  - internal/docs
  - internal/frontmatter
  - internal/templates/files/docs
  - internal/templates/files/architecture.md
  - internal/templates/files/glossary.md
generated: true
---

# Doc front matter

<!-- good-vibes:generated doc-front-matter -->
Every Markdown file under `docs/` starts with YAML front matter. Keys are strict: an unknown key fails to load, so a
typo cannot hide. A blank line separates the closing `---` from the body; the templates and `good-vibes done` write one,
and the Markdown linter requires it.

## Adopting existing docs

`good-vibes docs adopt [path...] [--dry-run]` adds the header to docs that have none. A path limits the work to those
files and folders, and `--dry-run` prints the plan without writing anything.

## Fields

| Field | Type | Required | Meaning |
|---|---|---|---|
| `id` | string | yes | ID is the stable identifier used by `docs get` and `related`. |
| `title` | string | yes | Title is the human title. |
| `type` | string | yes | Type is one of the configured doc types. |
| `summary` | string | yes | Summary is one sentence, used in `llms.txt` and `docs list`. |
| `area` | string | no | Area is the name of a declared `docs.areas` area; decision docs only. |
| `covers` | list of strings | no | Covers lists project-relative files or directories the doc describes; a directory covers every path under it. |
| `touched` | list of strings | no | Touched lists historical project-relative paths on `decision` docs; it is not checked for disk existence. |
| `tags` | list of strings | no | Tags are free-form labels for `docs list --tag`. |
| `related` | list of strings | no | Related lists ids of related docs; each must resolve on non-decision docs. |
| `replaces` | list of strings | no | Replaces lists decision doc ids this ADR replaces; each must be another decision doc. |
| `closed` | string | yes on decision docs | Closed is the UTC date the change closed, `YYYY-MM-DD`; `good-vibes done` writes it. |
| `tickets` | list of strings | no | Tickets are `<system>:<key>` ticket references copied from the proposal; decision docs only. |
| `builds_on` | list of strings | no | BuildsOn lists decision doc ids this ADR builds on, from the proposal's `depends_on`; decision docs only. |
| `breaking` | string | no | Breaking is one sentence on a breaking change: what broke and what to do; decision docs only. |
| `budget` | table | no | Budget holds per-doc limits that replace the type's. |
| `generated` | bool | no | Generated marks a doc whose whole body is generator output. Lint allows only its H1 outside a generated region and skips its budgets, and the impact list skips it because the drift check already proves it true. |
| `handwritten` | string | no | Handwritten records why a doc of a generate-first type has no generated region. Lint reports it once the doc gains one. |

```yaml
---
id: change-lifecycle
title: Change lifecycle
type: concept
summary: A change moves from a proposal through a design and a close-out to an ADR, the only record it leaves.
tags: [flow, changes]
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

A decision doc sits directly in `decisions/` when the repo declares no areas. Once `docs.areas` declares areas, it lives
in its area's folder at `decisions/<area>/<slug>.md`, and an ADR that another one replaces adds a `replaced/` level
under that area. An ADR with no declared area goes under `decisions/unsorted/`, with the same optional `replaced/`
level. `good-vibes docs area sync` moves each ADR to its folder and rewrites relative links to follow it. The type's
folder rule admits these subfolders.

The built-in budgets give each type a shape:

| Type | Max lines | Spans per 100 | Allowed fences | Diagram sections |
|---|---|---|---|---|
| `concept` | 250 | 60 | `mermaid` | Overview |
| `guide` | 300 | 60 | `sh`, `toml`, `yaml`, `json`, `text`, `mermaid` | none |
| `runbook` | 200 | 60 | `sh`, `text`, `mermaid` | none |
| `reference` | 600 | none | any | none |
| `decision` | none | none | any | none |

A type also names an embedded `template`, which `good-vibes docs template <type>` prints. A type's `diagram_sections`
each need a fenced `mermaid` block: a missing section is a `section` finding, and one without a Mermaid fence is a
`diagram` finding. The `concept` default names Overview, so every concept doc opens with a diagram; the other defaults
require none. A [`budget` override](#budget-overrides) cannot lift this rule, because a doc that cannot draw its parts
belongs in another type.

`generate_first` marks a type whose docs should come from a generator. The default sets it on `reference`. A doc of that
type with no generated region warns [`hand-reference`](#lint-rules), and it may say why it has no source of truth in a
[`handwritten`](#fields) reason.

## High-level docs

Three docs are single files outside `docs.root`: `README.md` (`readme`), the architecture doc at `ARCHITECTURE.md`, and
the glossary at `GLOSSARY.md`. A project can rename them, turn one off, or add another with `[docs.high_level.<name>]`.
The table name is also the doc's type, so when a high-level doc carries YAML front matter the same rules apply:

```yaml
---
id: architecture
title: Architecture
type: architecture
summary: The system's parts, their boundaries, and the rules that hold across them.
---
```

YAML front matter is optional on high-level docs so files like `README.md` can omit it without GitHub rendering a
metadata table at the top of the repository. When a high-level doc has no leading `---` block, lint skips
front-matter-only checks (`id`, `title`, `type`, `summary`, `related`, `covers`, and duplicate `id`), and `llms.txt` and
`good-vibes docs list` exclude it; shape and body checks (`names-path`, `names-<vocab>`, `hand-table`, `hand-list`,
`generated-prose`, `fence-marker`, `fences-<lang>`, and `generated`) still run. If a high-level doc starts with `---`,
strict front matter rules apply.

`README.md` ships with `guard = "file"` and no `template`, and follows two rules: act as a Diátaxis front door and
signpost into `docs/`, and use an inverted pyramid (what it is, why it matters, and a bare-bones quickstart first).

A high-level doc skips the folder rule, because its path is the file itself. Lint checks the shape from its config
table: every `required_sections` heading exists, every `diagram_sections` section holds at least one fenced `mermaid`
block, no section exceeds `max_prose_lines` visible prose lines under one heading, and the doc stays within
`max_prose_words` visible prose words. Headings, code fences, HTML comments, generated regions, and indented code do not
count. A missing file is not a finding; a `path = ""` turns the doc off.

With `guard = "entries"`, as the glossary uses, the file is one `##` heading per term. The body is the definition, then
an optional avoid line:

```markdown
## Run

One orchestrated execution of a change's TODO in its own worktree.

_Avoid:_ job, session
```

Lint checks that terms are unique ignoring case and that each has a definition, and warns when a definition exceeds
`max_entry_words` words. It also warns when a term is named in no living doc and linked from no doc, so a term that
lives only in code moves to a code comment. A guard also decides which edits need an accepted change that amends the
doc. See [configuration](config.md#high-level-docs) for the table keys.

## Budget overrides

A doc that needs more room than its type allows carries a `budget` block:

```yaml
budget:
  max_lines: 1150
  max_spans_per_100_lines: 70
  extra_fences: [toml, sh, markdown]
  reason: The run loop has many knobs and no reference doc yet.
```

`max_lines` and `max_spans_per_100_lines` replace the type's caps for this doc; set one to `0` to lift it.
`extra_fences` adds to the type's allowed list, so the block names only the exceptions; a type that allows any language
stays open. `reason` is required.

Lint reports an override with no reason, and one the doc no longer needs: a doc that fits its type budget without the
override gets a `budget-override` finding that says to remove it. So an override only loosens a cap the type sets; with
no type budget, the doc already fits. A [`generated: true`](#whole-doc-generation) doc skips budgets and override
findings entirely, because its generator owns its size. The block travels with the doc through a rename, and a reviewer
sees it in the same diff as the doc that needs it.

## Markers

A fence that is right by construction or foreign on purpose opts out of the fence checks with a `good-vibes:unchecked`
HTML comment on the nearest non-blank line above it:

````markdown
<!-- good-vibes:unchecked a mise.toml, not good-vibes config -->

```toml
[tools]
```
````

The comment must give a reason and sit above a fence. A marker with no reason or with no fence below it is a
`fence-marker` finding. The marker exempts the fence whether or not its language has a configured check, so it stays
valid before a project turns a check on.

## Whole-doc generation

A doc whose entire body comes from a generator sets `generated: true`. The generator prints the intro and every section;
the doc keeps its front matter, and its H1 may sit outside a region. Lint reports any other hand-written line outside a
generated region as `generated-prose`, and skips the doc's budgets because the generator owns its size. The impact list
skips the doc too: the drift check already proves it true, so nobody spends a turn judging it. The markers and their
`docs.generated` tables work as in [generated regions](../concepts/living-docs.md#generated-regions).

## Lint rules

`good-vibes docs lint` checks:

- `front-matter`: required front matter fields are present
- `summary`: summary is one plain sentence: no code fence, no second line, no trailing colon or list marker such as `1.`
  or `a.`, and no more than `docs.lint.summary_max` characters (240 by default; `0` turns the cap off)
- `summary-short`: summary reaches `docs.lint.summary_min` characters (40 by default, and `0` turns the warning off)
- `type`: `type` is configured and the doc lives in that type's folder
- `section`: every required section for the type exists
- `diagram`: every section in the type's `diagram_sections` holds a fenced `mermaid` block
- `prose`: no high-level doc section exceeds `max_prose_lines` visible prose lines under one heading, and the doc stays
  within `max_prose_words` visible prose words; headings, fences, HTML comments, generated regions, and indented code do
  not count
- `entries`: a high-level doc with `guard = "entries"` has one `##` heading per term, each unique ignoring case and
  defined
- `entries-length`: a term's definition, not counting its `_Avoid:_` line, stays within `max_entry_words`; always a
  warning
- `entries-unused`: a term in a `guard = "entries"` doc is named in some non-ADR, non-generated doc or linked by its
  anchor from any doc; always a warning
- `budget-lines`: a doc stays within its type's line budget
- `budget-spans`: a doc stays within its type's code-span density budget
- `budget-fences`: every fence uses a language its type allows; a bare fence counts as `text`
- `budget-override`: a `budget` override gives a reason and is still needed
- `generated-prose`: a `generated: true` doc has no hand-written line outside a generated region other than its H1, and
  its type budgets are skipped
- `id`: ids are unique
- `related`: every `related` id resolves on non-decision docs (decision docs keep historical ids even after a living doc
  is retired)
- `anchor`: a link into another Markdown file's heading names an anchor that heading produces (GitHub style, case
  ignored); always a warning in decision docs
- `covers`: every `covers` entry is a plain project-relative path, listed once, and exists; a decision doc carries none
- `covers-overlap`: non-decision docs do not have overlapping `covers` entries: same-type docs with identical or nested
  `covers` always report, and cross-type docs report unless either names the other in `related`
- `touched`: only decision docs carry `touched`; each entry is a plain, unique project-relative path and is never
  checked for disk existence
- `area`: when `docs.areas` declares any areas, a decision doc has an `area` that is declared there; a repo with no
  declared areas skips the rule
- `replaces`: only decision docs carry `replaces`, and every entry resolves to another decision doc, so an ADR never
  replaces itself or a living doc
- `closed`: only decision docs carry `closed`, and every decision doc carries one as a `YYYY-MM-DD` date
- `tickets`: only decision docs carry `tickets`
- `builds_on`: only decision docs carry `builds_on`, and every entry resolves to another decision doc
- `breaking`: only decision docs carry `breaking`
- `adr-folder`: a decision doc sits where its `area` and `replaces` fields put it; a wrong folder names the expected
  path and `good-vibes docs area sync`
- `area-size`: no declared area holds more live ADRs than `docs.lint.area_max_live` (25 by default, and `0` turns the
  cap off)
- `hand-table`: a table of three or more names from one configured vocabulary is hand-written; make it a generated
  region
- `hand-list`: a bullet list of three or more names from one configured vocabulary is hand-written; make it a generated
  region
- `hand-reference`: a doc of a generate-first type has a generated region or a `generated: true` flag, or records why in
  `handwritten`; always a warning
- `handwritten`: a `handwritten` reason on a doc that now has a generated region is reported; remove it
- `fence-marker`: every `good-vibes:unchecked` marker gives a reason and sits above a fence
- `fences-<lang>`: a fenced sample passes the check configured for its language
- `names-path`: a path named in prose exists
- `names-<vocab>`: a name in prose matches its configured vocabulary
- `root-doc`: top-level Markdown files outside `docs.root` are configured under `[docs.high_level.<name>]`, are standard
  repository meta-files, or match `docs.lint.root_doc_ignore`

The built-in types set these budgets; a new type starts with them off until it sets `max_lines`,
`max_spans_per_100_lines`, or `allowed_fences`; see [configuration](config.md#doc-types). A doc can loosen them with a
[`budget` override](#budget-overrides). The diagram rule follows `diagram_sections`, which the `concept` default sets.
High-level docs use their own `max_prose_lines`, `max_prose_words`, and `diagram_sections` instead.

See [code fences](../concepts/living-docs.md#code-fences) for the fence checks a marker opts out of.

`docs lint --fix` rewrites a decision doc's summary when the summary rule fails: it uses the first sentence of the
Decision section, or the title when that sentence fails too. A `summary-short` finding is left alone, because code
cannot write a better sentence than the one it has. Other doc types are reported and left alone for the same reason.

For a high-level doc, the folder rule is replaced by its configured path, and the diagram, prose, and entries rules
above apply too.

Severity comes from the config. Changed files use `docs.lint.changed` and everything else uses `docs.lint.existing`.
Both accept `off`, `warn`, or `error`. A missing `covers` entry uses the changed level when the entry, or a path under
it, changed, so a change that deletes code fails until the doc covering it drops the entry. `covers-overlap` and
`root-doc` use `docs.lint.covers_overlap` and `docs.lint.root_docs` (both default to `warn` and accept `off`, `warn`, or
`error`). `area-size` and `summary-short` are always warnings: splitting an area and writing a fuller sentence are
advice, and `docs lint --fix` cannot write a better summary than the one it has.
<!-- good-vibes:end doc-front-matter -->
