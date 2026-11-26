---
id: adr-doc-name-check
title: Check that names in docs still exist
type: decision
summary: Teach lint to check code spans against repo paths and project vocabularies.
area: docs
closed: "2026-11-17"
---

# Check that names in docs still exist

## Context

Most doc rot is concrete: a doc names a file, flag, command, or config key that was renamed or removed. A reader who
copies `implement.mode` or `implement.worker_harness` gets an error, and nothing told the author. This repo has already
lived it: the config reference keeps a paragraph explaining that `implement.mode` and `implement.worker_harness` are
gone.

Today's lint checks front matter and sections. It never reads the names a doc mentions in code spans.

```mermaid
flowchart LR
  R[rename a flag or key] --> D[docs still name the old one]
  D --> L[lint: front matter OK]
  L --> U[reader hits the error]
```

## Goals and non-goals

**Why now:** rename-driven rot is the cheapest drift to catch with code, and the doc impact review should spend its
judgment on behavior, not on spelling.

**Success looks like:**

- Lint checks that every project path written in a code span exists.
- A project can declare name vocabularies, each a pattern plus a command that lists the valid names. `check` reports a
  code span that matches a pattern but is not in the list.
- Findings follow the existing lint levels, so changed docs fail and untouched docs warn.
- This repo declares vocabularies for its commands, flags, and config keys.

**Non-goals:**

- Parsing source code to find symbols. The project's command decides what exists.
- Checking prose outside code spans, or links to external sites.
- Checking ADRs. They record history, and old names belong there.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BD[doc] --> BL[lint: front matter, sections]
  end
  subgraph After
    AD[doc code spans]:::new --> AL[lint]
    AP[paths in the repo] --> AL
    AV[vocab commands<br/>from config]:::new --> AL
    AL -->|unknown name| AF[finding]
  end
  classDef new stroke-width:3px
```

Teach lint to read code spans. Paths check against the tree with no setup. Other names check against vocabularies a
project defines in config, each listed by a command the project owns. This repo's vocabularies come from the generator
tool that `generated-docs` adds, which is why this change waits on it.

**Why this way.** It is what rust-analyzer's architecture lint and Swimm's smart tokens do: tie a doc to names, not file
dates, so it fails only when the name breaks. A vocabulary command keeps good-vibes language-agnostic. Guessing which
spans are symbols without a list would flood docs with false findings.

**Why `medium`.** It extends the lint seam with Markdown parsing and command-backed vocabularies, and needs judgment to
keep false positives low across placeholders like `<slug>` and example snippets.

## Consequences

- Renames now break the build instead of the reader. A changed doc that names a missing path fails lint, and pre-commit
  runs that lint. The full `check` fails a code span naming a command, flag, or config key that the project's own list
  commands do not print.
- The first run found real rot: `good-vibes close`, `good-vibes man`, a pinned version, and the removed `implement.mode`
  family were all still in the docs.
- The rule pushes examples into fences and run-time paths into `docs.names.path_ignore`. A guide that names a file that
  only exists in a user's project needs an ignore entry, or the prose must change.
- Prefix matching is loose. A known parent lets an unknown child pass (`good-vibes docs nonsense`), and a config key
  that stops at a table boundary passes the same way.
- The name check only guards text that quotes code. Prose that describes old behavior with no stale name in it passes.
  `doc-coverage` takes that on.

## Alternatives considered

- **Guess symbols from any backticked identifier.** With no list to check against, every example name would be a false
  positive.
- **Parse source code for symbols.** That is language-specific, and the project's own command already knows what is
  public.
- **Run the vocabulary commands in lint.** That would break the fast lint with no side effects that pre-commit relies
  on. Vocabularies run only in full `check` and `docs names`.
- **Exact matching for config keys.** Docs name tables such as `implement.verify` while the list holds leaves. Exact
  matching would force a list of every prefix, or awkward prose.

## Implementation notes

- `config-keys` uses `prefix` matching, not `exact` as designed. A listed key also matches when the name stops at a dot
  boundary inside it.
- A failed list command is one error pointed at `good-vibes.toml`, not a lint-level finding per span, because the
  vocabulary cannot be checked at all.
- `good-vibes docs names` treats every doc as changed, so it exits non-zero on any stale name.
- An explicit `docs.names.path_ignore` replaces the default instead of extending it, like every other config list. This
  repo repeats `changes/**` and `.good-vibes/**` for that reason.
- The argv runner moved from `internal/docs/generated` to `internal/docs/argv.go`, so generated regions and vocabularies
  share it.
- The per-turn `docs` check in this repo now runs `go run ./cmd/good-vibes docs lint`, so it tests the worktree's code.
  A run freezes its check list at start, so the first run after this change still used the installed binary.
- The `names-*` rules report line numbers counted from the end of the front matter, not from the top of the file.

## Follow-ups

- Fix the `names-*` line numbers to count from the top of the file. `tested-examples` does this with `Doc.BodyLine`.
- `README.md` still mentions `good-vibes man`, which does not exist. The name check does not scan files outside `docs/`;
  either scan `README.md` or fix it by hand.
- Tighten prefix matching for commands, so an unknown subcommand under a known parent fails, if it shows up in practice.
