---
slug: tested-examples
status: implementing
created: "2026-11-16"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-17T02:11:46Z"
effort: medium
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
