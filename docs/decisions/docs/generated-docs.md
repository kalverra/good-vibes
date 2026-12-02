---
id: adr-generated-docs
title: Check generated doc regions against their generators
type: decision
summary: 'Borrow the pattern of Cog and markdown-magic: a pair of comment markers names a region, config maps the region''s name to a command, and good-vibes replaces the region with the command''s output.'
area: docs
closed: "2026-11-17"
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

## Consequences

- A doc can now claim a region comes from a command. Two HTML comment markers name the region, a
  `[docs.generated.<name>]` table names the argv, and `good-vibes docs generate` replaces the body with its stdout while
  every byte outside the markers stays put.
- Drift is an error, not a note. A stale region fails `good-vibes check` and `docs generate --check` with exits that CI
  and the final gate can act on. This repo's command tables and config key table are generated, so a new flag or config
  key fails the gate until someone regenerates.
- Prose keeps its place. The explanation sits above or below the table and stays hand-written, which is the thing a
  whole-file generator cannot do.
- It got harder to add a setting or a command. A new config field needs a comment above it in `defaults.toml`, or a row
  in the `docgen:keys` block, and a new command needs a regenerated table. Skip either and the gate fails. That is the
  point, but it is real friction, and two files must move together when a region is renamed.
- The generated rows are terser than the hand-written ones. Flag choices, required flags, and caveats now live in prose,
  so a reader who skims only a table sees less than before.
- Full `check` got slower. Five regions mean five `go run ./tools/docgen` invocations, and the first compiles the CLI.
  `--fast` still skips the rule.
- Generators run as the user, in the user's repo, with the user's environment. That is the same trust as
  `implement.verify`, and also the same hazard: a generator that prints a date or an absolute path flaps.

## Alternatives considered

- **Whole-file generation.** Rejected because the prose that explains a table is the valuable part of a reference doc,
  and a file-level generator forces people to keep their sentences somewhere else.
- **Built-in cobra and TOML generators inside good-vibes.** Rejected because it only helps Go projects. The argv seam
  keeps good-vibes language-agnostic and matches the precedent set by ticket fetch commands.
- **A shell string instead of an argv list.** Rejected. An argv list needs no quoting rules and cannot pick up a shell
  profile.
- **Running generators in `docs lint`.** Rejected. Lint runs in pre-commit and must stay fast and side-effect free, so
  the rule lives in `check` and `docs generate`.
- **A separate `docs check` command.** Rejected as one command too many; `docs generate --check` sits next to the thing
  it verifies, and `check` already reports the same findings.

## Implementation notes

- The design's package sketch was wrong in three places, corrected as the code landed: `Find` takes the generator config
  as well as the scan, because it owns the "name has no table" error and the "table has no region" warning; `Region`
  carries `File` and `EndLine` so `Write` needs no project dir; and `Compare` is a function of its own.
- Markers inside a fenced or indented code block are examples, not regions. Without that rule the marker grammar shown
  in `docs/reference/config.md` would quietly become a live region.
- Normalization trims trailing whitespace per line, drops trailing blank lines, and keeps exactly one trailing newline.
  A LF doc stays LF and a CRLF doc keeps CRLF. Comparing normalized bodies means editor settings never cause a false
  diff, and `Write` skips a region that already matches, so a second run reports no changed paths.
- `docs generate` is not atomic on purpose. Broken markers are reported before rendering, one failing generator does not
  stop the rest, stale regions are still written, and the command exits non-zero. Only render failures are findings; a
  region that was just rewritten is not an error.
- A marker with no `[docs.generated]` table is an error; a table with no marker in any doc is a warning.
  `docs generate --check` prints that warning even when the name filters select other regions, because the whole docs
  tree is scanned.
- `tools/docgen commands --group` takes a doc-table name, not a cobra group id. The Changes table merges the Change flow
  and Orchestrated runs groups, the Git hooks table picks `hooks` out of the Setup CLI group, and Setup excludes `hooks`
  so each command appears once. Command rows are alphabetical, as cobra orders them.
- `config-keys` reads `internal/config/defaults.toml` relative to the project root. Started from another directory it
  fails with a read error rather than printing a wrong table. It also refuses to emit a table that is missing a schema
  key or contains a row for no key, so a new setting cannot silently vanish.
- The repo's `docs-generated` final check runs `go run ./cmd/good-vibes docs generate --check`, not the installed
  binary, so it tests the worktree's source. This matters more than it sounds: an older installed binary rejects an
  unknown `[docs.generated]` table at config load and fails every command, including the per-turn `docs` check.
- A generator's argv is cached by exact argv within a run, so two tables with the same command share one execution and
  the first table's timeout applies. Give a table that needs a different limit its own argv.

## Follow-ups

- **Ship the gate with the change.** This run's saved final verify was captured before the `docs-generated` check
  existed, so the gate never executed it; `docs generate --check` and a full `good-vibes check` were run by hand and
  were clean. The next run exercises it in the gate. If it fails, fix the check wiring rather than the tables.
- **Build `docgen` once per run.** Replace five `go run ./tools/docgen` calls with one build per check, or with a single
  generator invocation that emits every table. Worth proposing when the first-region compile shows up in someone's check
  timings.
- **Say what to do when a config key outruns the binary.** A repo that adds `[docs.generated]` while an older
  `good-vibes` is installed gets a config load failure with no hint. Either make the error name the upgrade
  (`min_version`), or add a line to the `docs` skill and `docs/reference/config.md` about installing the matching
  binary.
- **Scope the unused-generator warning to the requested names.** `docs generate --check commands-setup` warns about
  unrelated unused tables. Low stakes, but it reads as noise in a targeted run.
- **Revisit the double read.** `Find` reads each doc file again after `docs.Scan` has already parsed it, to keep byte
  offsets exact. Fine today; worth proposing a change if a large docs tree makes `check` slow.
