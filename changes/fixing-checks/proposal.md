---
slug: fixing-checks
status: implementing
created: "2026-11-15"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-15T09:10:21Z"
amends:
    - glossary
effort: medium
---

# Let a check fix what it reports

## Context

The gate has two kinds of step. `fix` is an anonymous list of commands that run first, one at a time, before any check.
Their exit status is logged, never gated, and they are skipped together or not at all, keyed on one digest of the whole
tree. `checks` are named commands that run after, in parallel when configured, gated on exit status, each keyed on its
own `paths`.

Many real tools are both at once. `golangci-lint run ./... --fix` rewrites what it can and reports what it could not.
`eslint --fix`, `ruff check --fix`, and `go mod tidy` work the same way. Today such a tool fits neither kind, so a
project configures it twice. This repo's own `good-vibes.toml` is the example: `golangci-lint run ./... --fix` in `fix`,
and `golangci-lint run ./...` as the `lint` check. The second run's only job is to report what the first left behind,
and it pays a full linter startup to do it.

```mermaid
flowchart LR
  subgraph gate today
    F["fix: anonymous, serial, ungated<br/>one whole-tree key"] --> C[checks: named, parallel, gated]
  end
  T[tool with --fix] --> F
  T -->|configured again without --fix| C
  C -.->|writes files| W["warning: move it to fix"]
```

Putting `--fix` in the check instead does not work either. The gate treats the rewrite as a config mistake: it warns
`verify checks changed files (move them to fix)` and prints the paths, even though the command exited zero and did
exactly what it was asked. That run's pass is not stored, because the tree moved while the check ran, so the next gate
or worker run repeats the command instead of reusing the pass that cleaned the tree.

Two more problems come from the anonymous list. Its skip key covers the whole tree, so editing a doc reruns every fixer.
And its commands carry no `paths`, so a project cannot say a formatter only cares about `.go` files. Meanwhile a fixer
cannot simply join the check batch: a command that edits source while `go test` reads it is a race, so fixers must stay
ahead of every reader.

## Goals and non-goals

**Why now:** a project that lints with a `--fix` mode pays for two runs whenever its lint inputs change, and the warning
tells operators to keep that split instead of letting one step do both jobs.

**Success looks like:**

- One configured step can rewrite files and report what it could not fix, running once per gate instead of twice.
- A check marked as fixing may rewrite files without a config warning. Its exit status gates the run like any other
  check; an unmarked check that writes still gets the warning.
- Its rewrites are attributed to its name in the verify log, the worker feedback, and the reviewer summary.
- Fixers run before readers, one at a time, so no check reads a file a fixer is writing.
- A fixer's `paths` decide both when it runs and when its last result is stale, so an unrelated doc edit does not rerun
  the linter.
- A worker can run a fixer by name and see the paths it changed; the next task gate reuses that work when the covered
  inputs have not changed again.
- One config shape: the anonymous `fix` list is gone, and an old config fails with a message that says how to migrate.

**Non-goals:**

- Looping a fixer until the tree stops changing. A fixer runs once per gate; anything left is a normal gate failure and
  the next round handles it.
- Ordering fixers by cost, dependency, or discovered graph. Config order is the rule.
- Running fixers in parallel, with each other or with readers.
- Committing or checkpointing what a fixer wrote. Task commits stay as they are.
- Reusing a fixing check's pass after its covered inputs change again, or changing the final gate's fresh-run rule.

## Decision

```mermaid
flowchart LR
  subgraph gate after
    X["fixing checks: named, serial first,<br/>gated, keyed per paths"]:::new --> R[reading checks: named, parallel, gated]
  end
  T[tool with --fix] --> X
  X -->|paths it changed| LOG[log, feedback, summary]:::new
  W[worker runs verify lint]:::new --> X
  classDef new fill:#d4f4dd,stroke:#2a7
```

A check gains one flag that says it may rewrite files. Steps marked that way run first, in config order, one at a time;
every other check runs after them, in parallel when configured. A fixing check's exit status gates the run, so one
`--fix` command both cleans the tree and reports what is left. The paths it rewrote are recorded against its name, in
the log, the worker feedback, and the reviewer summary. An unmarked check that writes keeps the current `checks changed`
warning; only an intended rewrite loses it.

A fixing check's pass describes the tree it leaves. The pass and its rewritten-path record are keyed on the check's name,
command, environment, and the digest of the files its `paths` match, so an unrelated edit neither reruns it nor loses its
record, while a later covered edit makes the pass stale. `good-vibes verify <name>` runs a fixer the same way and says
which paths it changed, letting the next task gate reuse the pass; the final gate still runs fresh. The `fix` list
disappears; config validation turns an old `fix` list into a migration error, and the docs, prompts, and shipped example
switch to fixing checks.

This beats keeping the `fix` list beside a flag, which leaves two shapes for one job and keeps the whole-tree skip key.
It beats gating only exit status and ignoring rewrites, which keeps a fixer's edits invisible to the reviewer. It has to
keep the serial-before-parallel order: a fixer in the parallel batch would race every reader over the same files.
Effort is medium: the ordering rule and the reuse key are contracts the gate, the verify command, the prompts, the log,
and the final gate must all agree on, though each rule is local and testable.

The glossary's **Gate** entry stops describing "the fix commands first, then every check" and describes one ordered set
of named steps with the fixing ones first; a new **Fixing check** term names the step. That is why this change declares
`amends: [glossary]`.
