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

Across 581 worker sessions as of 2026-12, workers made no `docs for` calls. In 35 propose and design sessions, planners
made 466 doc reads and 97 ADR reads against 27 code reads, and ran `docs for` 18 times.

## Overview

```mermaid
flowchart LR
  CODE[Code and decisions] --> DOCS[docs/]
  DOCS --> T[Concepts, guides,<br/>runbooks, reference]
  DOCS --> A[ADRs]
  LINT[Lint, names, fences] --> DOCS
  DOCS --> MAP[llms.txt maps]
```

## Principles

A doc earns its place by telling a reader or an agent what the code cannot. Six principles keep that true, and each has
two halves: the cheap check that catches the common failure, and the judgment only a writer can make.

| Principle | Code checks | You judge |
|---|---|---|
| Explain what code cannot | `budget-lines`, `budget-spans` | Is this a concept, or a retelling of the code? |
| Generate what can be | `hand-table`, a stale generated region | Which other facts are mechanical? |
| Little code, tested code | `budget-fences`, the fence checks | Does this example earn its place? |
| Stay true | `names-path`, vocabulary names, generated drift, the docs pass | Does the prose match the code? |
| Easy to find | `summary`, the ADR map, `good-vibes docs get` | Do the title and summary say what a reader seeks? |
| One home per fact | `covers-overlap` | Does another doc already own this rule, or does it belong in a code comment? |

The sections below say how each check works. A doc that trips one has two fixes: make it true, or give it a
[`budget` override](../reference/doc-front-matter.md#budget-overrides) with a reason when the doc genuinely needs the
room. The override lifts a number, never the judgment.

## Docs vs. code comments

Keep each kind of explanation in the layer that owns it:

| Layer | What belongs here | Examples |
|---|---|---|
| **Code comment** | Local *why* scoped to one function or file | Invariants, edge-case guards, ordering constraints, performance bounds |
| **Living doc** | Cross-cutting mental models and contracts | Package roles, workflows, runbooks, flags, schemas, external interfaces |
| **ADR** | Historical *why* | Alternatives considered, trade-offs, consequences |

When a surprising constraint comes from an ADR, add a one-line code comment pointing to the ADR instead of restating it.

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

Three single files sit outside `docs/`: `README.md` is the repository's Diátaxis front door, `ARCHITECTURE.md` shows the
system as diagrams, and `GLOSSARY.md` fixes the words the code and docs use. All three are configured under
`[docs.high_level.<name>]`, and `good-vibes init` writes any with a `template` when the file is missing. A
template-backed doc is a [starter doc](../../GLOSSARY.md#starter-doc) the guard skips until a filled copy is committed;
see the [config reference](../reference/config.md). A project can rename, add, or turn one off without a lint change.

`README.md` uses `guard = "file"`, has no template, and omits YAML front matter by default so GitHub does not render a
metadata table at the top of the repository. It follows two rules: act as a Diátaxis front door and signpost that routes
readers into `docs/` instead of duplicating them, and use an inverted pyramid that leads with what the project is, why
it matters, and a bare-bones quickstart.

The architecture doc has four sections: Overview, Code map, Invariants, and Cross-cutting concerns. Each one leads with
a Mermaid diagram, and prose only adds what the diagram cannot carry. Lint requires a diagram in every section and caps
the prose lines per section and the prose words across the whole doc, so the doc stays a map instead of an essay.

The glossary holds one `##` heading per term. The body is the definition, then an optional `_Avoid:_` line. Adding a
term is free; redefining or removing one needs a change that amends the glossary. Lint checks that terms are unique
ignoring case and that each has a definition.

Any other top-level Markdown file outside `docs/` emits a `root-doc` finding unless it is a standard repository
meta-file (listed in [the front matter reference](../reference/doc-front-matter.md#lint-rules)), matches
`docs.lint.root_doc_ignore`, or belongs under `docs/` or `[docs.high_level]`.

## Front matter

Every doc under `docs/` starts with YAML front matter: an id, a title, a type, and a one-sentence summary;
`good-vibes docs adopt` adds a header to docs that lack one; see
[the commands reference](../reference/commands.md#good-vibes-docs-adopt). High-level docs may omit front matter: they
skip front-matter checks, are excluded from `llms.txt` and `docs list`, and still get body and shape checks. The full
field list is in [the front matter reference](../reference/doc-front-matter.md).

`covers` names the code a doc describes. Each entry is a plain project-relative path, a file or a directory, and a
directory covers every path under it. Globs are not allowed: an old `sources` glob grew to match files the doc never
described. Lint checks that each entry exists, is listed once, and never appears on a decision doc; decision docs use
`touched` (historical paths, unchecked on disk) and `related` (ids allowed to outlive retired docs) instead. A path a
change deletes fails lint until the doc that covers it drops the entry, even when the change did not edit the doc.

To prevent duplicate docs, `covers-overlap` checks non-decision docs for identical or nested `covers` entries. Same-type
overlaps always report so one topic stays in one doc; cross-type overlaps (such as a concept and a reference doc) stay
quiet when either doc links to the other via `related`.

## Names in code spans

Inline code is a claim that a name exists. Lint checks paths in code spans: a path resolves from the project root, or
from the doc's folder when it begins with `./` or `../`, and a trailing line number or anchor is ignored. The rule skips
spans that look like placeholders, globs, URLs, or home paths, and it skips a span whose first folder is not at the
project root, so `owner/repo` and `llms.txt` never warn.

Paths that exist only at run time, such as an example change folder, are skipped with `docs.names.path_ignore` globs;
the default covers the change folder and the run state. `docs.names.exclude` skips whole docs, such as ADRs. A changed
doc fails on a missing path and an untouched one warns, like every lint rule. Code samples belong in fences: a fence is
skipped, so an example never needs an exclusion.

A `[docs.names.vocab.<name>]` table adds a vocabulary: its `pattern` selects code spans, and its `list` argv prints the
names that exist. A span that matches a configured vocabulary must name something that command prints; the full
`good-vibes check` and `good-vibes docs names` report one that does not, and the fix is to rename it or move the example
into a fence.

The rule reads the spans `markdown.CodeSpans` returns. A fence and an HTML comment contribute no spans, and a span that
wraps keeps its first line:

<!-- good-vibes:generated example-code-spans -->
```go
body := "Use `internal/cli/cli.go` and a `span\nthat wraps`.\n\n" +
	"```sh\n`fenced`\n```\n\n" +
	"<!-- `commented` -->\n"
for _, span := range markdown.CodeSpans(body) {
	fmt.Printf("%d: %s\n", span.Line, span.Text)
}
```

```text
Output:
1: internal/cli/cli.go
1: span that wraps
```
<!-- good-vibes:end example-code-spans -->

## Code fences

A fence is a code sample. A `[docs.fences.<lang>]` table turns on the check for one fence language: its `check` argv
reads one sample on stdin and exits non-zero to fail it, and a `line N: reason` line on stderr points at line N of the
sample. A full `good-vibes check` runs each unique sample once, several at a time, and maps a finding back to the file
line an editor opens. A language with no table is not checked, so `bash` and `sh` stay separate. `check --fast` skips
these checks because a check may compile code.

Some samples are right by construction or are history, so they never run: a fence inside a generated region, a fence in
a decision doc, and a fence under a marker. Some other samples are foreign on purpose: a `mise.toml` that only looks
like good-vibes config, for example. Opt such a fence out with a `good-vibes:unchecked` HTML comment on the nearest
non-blank line above it; [the front matter reference](../reference/doc-front-matter.md#markers) shows the marker.

The comment renders as nothing. It must give a reason, and it must sit above a fence: lint reports a marker with no
reason or with no fence below it. The marker exempts the fence whether or not its language has a configured check, so a
marker stays valid before a project turns a check on.

## The map

`good-vibes docs index` writes `docs/llms.txt`, a flat map of titles, paths, and summaries grouped by type, with the
high-level docs first under `## High-level`. A type with `own_map = true` moves into `<dir>/llms.txt`, and the main map
holds one link to it. The default gives ADRs `docs/decisions/llms.txt`, so history does not bury the living docs.
Decision lists sort newest first by their `closed` date, ties by id, and an ADR with no date last. Each ADR line carries
the date when it has one: `- [Title](file.md) (2026-11-25): summary`.

When `good-vibes.toml` declares `[docs.areas.<name>]`, the ADR map becomes two levels. `docs/decisions/llms.txt` lists
one line per area with its summary and live count, and each `docs/decisions/areas/<area>.txt` lists that area's ADRs,
live ones first and replaced ones after, each replaced one linking the ADR that replaced it. Both lists use the same
newest-first order and date on each line. An ADR with no area goes in `areas/unsorted.txt` until it gets one. The top
map's size follows the area list, not the number of ADRs, so a reader opens a small map and then one area. With no
declared areas the map stays flat, as it was.

`good-vibes check` warns once for each map that no longer matches the tree, including an area map left behind by a
removed area; `good-vibes docs index` deletes that orphan. To look up docs from code, run
`good-vibes docs for <path...>` (`--type`, `--json`, `--git`): it returns living docs whose `covers` overlap the path
and ADRs matched via `touched`, transitive `related` ids, or git history.

## Generated regions

Some facts in a doc are mechanical: the command table, the config keys, an API surface. A generated region keeps that
text produced by code instead of copied by hand. Two HTML comments on their own lines mark the span, so the markers
vanish when the doc renders.

The name matches a `[docs.generated.<name>]` table whose `run` argv prints the body and whose optional `timeout` bounds
one run. It runs from the project root with the project's config, so it can read the code. A marker inside a code fence
or an indented block is an example, not a region. The `[docs.generated.<name>]` key table lives in
[the config reference](../reference/config.md#keys).

A generated region can also come from a Go example test. `docgen example <dir> <ExampleName>` prints the example's body
in a `go` fence plus the output its `// Output:` comment expects in a `text` fence, so the sample a reader copies is the
sample `go test` runs. An example with no `Output:` comment is an error; register it with the package directory and
example name.

`good-vibes docs generate` runs the generators and rewrites stale bodies; `--check` reports drift without writing. A
full `good-vibes check` reports an out-of-date region as an error, because a generated region has one right answer, and
`check --fast` skips it since a generator may compile code. Output compares with trailing whitespace trimmed and one
final newline, so editor settings do not matter. Generators must be deterministic: a date or an absolute path makes the
region flap.

A doc can declare its whole body generated with `generated: true`. The generator prints the intro and every section, so
the only line lint allows outside a region is the H1; any other is a `generated-prose` finding. Budgets do not apply,
and the [impact list](#doc-impact) skips the doc because a stale body already fails the drift check. A doc with only
some regions keeps its prose and stays on the list.

A table of three or more names from one configured vocabulary is a `hand-table` finding: make it a generated region. The
rule reads only the vocabulary patterns, never the list command, so `docs lint` and `check --fast` see it. It skips docs
under `docs.names.exclude`, so ADR history stays hand-written; a curated subset can still be generated.

## Doc impact

A doc is the system as it is now, so the question is not when someone last read it but whether the current diff makes it
wrong.

- **In a run**, the docs pass gets the impact list on every round: the docs whose `covers` entries hold a changed path
  and that the diff did not edit. It opens each one and writes `still true: <why>` or
  `stale: <what is wrong and the fix>` under `## Docs checked`. A stale doc becomes a `[Docs]` finding and starts a fix
  round; once the worker edits it, the doc is in the diff and drops off the next list. An added or raised
  [`budget` override](../reference/doc-front-matter.md#budget-overrides) is a `[Docs]` finding too, unless its reason
  holds: the doc still needs the room, and the reason says what for. The docs map and the list of docs the run touched
  are the fallback for docs with no `covers` entry; the docs pass sees them on every round, and a custom final reviewer
  sees them on its first turn only.
- **In a session**, run `good-vibes docs impact --base <change base>` before writing the close-out. It lists the docs
  whose `covers` entries the change touched and that the change did not edit. Open each one, update the ones the change
  made wrong, and list each verdict in the close-out's `Docs checked` section as `updated` or `still true: <why>`.

ADRs under `decisions/` are history. A change adds a new one; it never edits an old one to match current behavior.

## Pruning

When docs accumulate duplication, local code-retelling, or stray root files, run a whole-tree audit with the
`gv-docs-prune` skill (`good-vibes guide docs-prune` or `.agents/skills/gv-docs-prune/SKILL.md`). Work inside a normal
change so every edit and deletion is reviewed.

Apply the reader test: name the person or planner who needs each doc (see [Readers](#readers)); delete a doc with no
reader or move its facts into code comments. Audit generate-first: wire each `hand-reference` finding's native source as
a `[docs.generated.<name>]` command or record a `handwritten` reason; the `docs` skill lists the tools. Resolve
`covers-overlap` and `root-doc`, link restated rules, move local invariants into code comments, drop stale `budget`
overrides, and respect the high-level doc guards the skill names.

## Coverage

`good-vibes docs coverage` finds the other half of the map: code directories no `covers` entry reaches. A code directory
holds at least one tracked file directly. The docs root, the change folder, hidden folders, and `docs.coverage.ignore`
globs are skipped. An entry covers its own directory and everything under it, and a file entry covers the directory that
holds it.

The report is advice, not a gate: map the packages worth a doc first and leave the rest; the command keeps the gaps
visible without failing every unmapped folder. See [the config reference](../reference/config.md#coverage-report).

## Lint levels

Changed docs are checked harder than existing ones. The defaults are `docs.lint.changed = "error"` and
`docs.lint.existing = "warn"`. `docs.lint.covers_overlap` and `docs.lint.root_docs` both default to `"warn"` and accept
`"off"`, `"warn"`, or `"error"`. A full CI pass uses `good-vibes docs lint --all` to treat every doc as changed.
