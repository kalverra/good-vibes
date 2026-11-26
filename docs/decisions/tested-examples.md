---
id: adr-tested-examples
title: Check the code samples in docs, and pull longer ones from tests
type: decision
summary: Two mechanisms, both in config so good-vibes stays language-agnostic.
area: docs
closed: "2026-11-17"
---

# Check the code samples in docs, and pull longer ones from tests

## Context

The `docs` skill says "code samples must run", and nothing checks it. This repo's living docs hold 77 fenced samples
outside diagrams. Most are shell commands in guides and TOML snippets in `config` and `orchestrated-runs`. The name
check reads inline code spans and skips fences on purpose, so a fence can use a removed flag or a config key that fails
to load, and no check sees it.

Go already solves this for Go code: an `Example` function is compiled and run by `go test`, and its output is compared
with the `// Output:` comment. good-vibes cannot use that inside Markdown, and most samples here are not Go anyway.

```mermaid
flowchart LR
  F[fenced sample in a doc] --> S[name check skips fences]
  S --> R[reader copies it]
  R --> E[unknown flag or bad key]
```

## Goals and non-goals

**Why now:** generated regions give us a way to splice text from code, and the name check gives us vocabularies. Both
are close to what checked samples need.

**Success looks like:**

- A project maps a fence language to a check command, the same way it maps a vocabulary to a list command. The command
  gets the sample and fails with a reason. Lint reports a failing sample at the usual changed/existing levels.
- This repo checks `toml` fences by loading them as config, and `sh` fences by parsing each `good-vibes` line against
  the CLI without running it.
- A longer sample can be a generated region whose body comes from a test file. Go `Example` functions are the first
  source, so the sample in the doc is the one `go test` runs.
- A fence can opt out with a marker when it is deliberately wrong or partial, and the marker needs a reason.

**Non-goals:**

- Running shell samples. Parsing catches renamed commands and flags without side effects. Full runs belong in tests.
- Checking fences in ADRs. Their samples are history.
- Inferring a check for languages nobody configured. An unconfigured language is skipped.
- Cutting the number of samples. That is the budget in `doc-principles`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BF[fence] --> BX[unchecked]
  end
  subgraph After
    AF[fence] --> AL{language configured?}
    AL -->|yes| AC[check command<br/>parse, load, no side effects]:::new
    AL -->|no| AS[skipped]
    AT[Example test<br/>run by go test]:::new --> AG[generated region]
    AG --> AD[doc]
    AC -->|fails| AR[lint finding]
  end
  classDef new stroke-width:3px
```

Two mechanisms, both in config so good-vibes stays language-agnostic. Short samples stay in the doc and a per-language
command checks them. Long samples move into a test and come back through a generated region, so the test is the source
and the doc is a copy that cannot drift.

**Why this way.** Parsing samples catches most of the drift we have seen, renamed flags and keys, at the cost of a
command per language. Running every sample would need a sandbox and fixtures for small gain. Moving every sample into
tests would turn a two-line command in a guide into a test file for no reason. Tools like `embedmd` and `mdox` splice
files into Markdown but do not check fences; good-vibes already has the splice, so only the check is new.

**Why `medium`.** It adds a fence-check seam to lint that mirrors the vocabulary seam, a new generator source in
`tools/docgen`, and needs care so a check command never has side effects and opt-outs stay rare.

## Consequences

- **Easier:** Code samples in living docs stay in sync with the CLI and config schema. Renaming a command, flag, or
  config key now fails `good-vibes docs fences` and `good-vibes check` on every `sh` or `toml` sample that uses it.
  Longer Go examples can live in `Example` tests and stay current via `docs generate`. All doc findings (`names-*`,
  `fence-marker`, `fences-*`) now report file line numbers rather than body-relative offsets.
- **Harder:** Full `good-vibes check` spawns a process per unique configured fence sample (under a `NumCPU` worker
  pool), and `good-vibes.toml` sets a 120s timeout on `docs.fences.toml` and `docs.fences.sh` to cover a cold
  `go run ./tools/docgen` compile. Self-contained `toml` snippets that reference profiles (such as `implement.effort`)
  must also declare those profiles in the snippet.
- **Revisit:** If per-sample `go run ./tools/docgen` invocations slow down `good-vibes check` as samples grow, build
  `docgen` once per check run instead of invoking `go run` per sample.

## Alternatives considered

- **One run per language with all samples:** Faster, but would require a framing protocol so standard tools like `jq .`,
  `taplo check -`, or `shellcheck -` could not be used directly. Deduplication, the worker pool, and Go's build cache
  keep per-sample runs cheap enough.
- **Running shell samples:** Rejected because execution needs sandboxes and fixtures and risks side effects; parsing
  catches renamed commands and flags safely.
- **Moving all samples into test files:** Rejected because turning short two-line CLI examples in guides into separate
  test files adds unnecessary overhead.
- **Opt-out in the fence info string:** Putting `unchecked` in the info string (e.g., ```` ```toml unchecked ````) leaks
  into renderers and cannot hold a multi-word reason cleanly; an HTML comment above the fence stays invisible.
- **Running fence checks in `docs lint` or pre-commit:** Rejected to keep `lint` fast and free of external commands.
- **Building TOML and shell checks into `good-vibes` core:** Rejected to keep `good-vibes` language-agnostic;
  `tools/docgen` owns repo-specific sample checks just as it owns vocabularies.
- **Executing the CLI with stubbed `RunE` or loading TOML via `config.Load` in a temp dir:** `Execute` runs persistent
  pre-run hooks that load config and touch the tree, and `config.Load` reads user config and environment variables.
  Using `Find` + `ParseFlags` + validators and `config.LoadLayer` isolates both checks.

## Implementation notes

- The plan assumed a single-table `[implement.effort]` TOML snippet would pass over defaults alone, but
  `implement.effort` values must name profiles defined under `implement.profiles`, and defaults ship none. The two
  `implement.effort` samples in `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` were expanded to
  declare the profiles they reference.
- `docgen sample sh` rebuilds the `cli.New(cli.App{Version: "dev"})` command tree for each line (so multi-line fences
  like `--merge` followed by `--checkout` do not fail `ValidateFlagGroups` across lines, and `--version` is registered).
- **Limits:**
  - `docgen sample sh` swaps `<placeholder>` tokens for typed dummy values (`x`, `1`, `1s`, `true`), so an
    enum-constrained flag accepts `x`. Also, `root.Find` stops at the first non-command word, so an unknown subcommand
    on a command that accepts positional arguments (e.g., `good-vibes docs nonsense`) is parsed as an argument.
  - `markdown.Fences` treats an indented `good-vibes:unchecked` marker (tab or more than three spaces) or a marker
    inside a generated region as code or generated output, not an opt-out.
  - A language-level command start failure drops findings for already-queued jobs of that language rather than
    cancelling in-flight pool jobs early.
  - `docgen example` prints only the function body (no imports), so surrounding prose must supply context, and it
    requires an `// Output:` (or `// Unordered output:`) comment.
  - Only `sh` and `toml` fences are configured in `good-vibes.toml`; `yaml`, `json`, `markdown`, and `text` fences stay
    unchecked.

## Follow-ups

None.

## Docs checked

- docs/concepts/change-lifecycle.md — still true: it covers the lifecycle and the high-level doc guard, and nothing in
  it contradicts the new fence check or marker rule. (claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it describes the `guide` command and the stub skills, and never describes
  the contents of the docs skill that gained a section. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — updated
- docs/guides/markdown.md — still true: it says a fence names its language and covers rumdl only, and it makes no claim
  about how fences are read or checked. (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — updated
