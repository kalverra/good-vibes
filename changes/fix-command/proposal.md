---
slug: fix-command
status: implementing
created: "2026-12-03"
summary: Add `good-vibes fix`, one command that rewrites every mechanical drift good-vibes can name, and run it in the implement gate and the pre-commit hook before any check reports.
accepted_by:
    - adam
accepted_at: "2026-12-03T18:33:55Z"
area: docs
amends:
    - architecture
    - glossary
complexity: medium
risk: medium
---

# Add a fix command for mechanical drift

## Context

Some failures have one right answer and no judgment in them: a missing final newline, a Markdown line that should wrap,
a stale `docs/llms.txt`, a generated doc region that drifted. Today the binary reports these and leaves the rewrite to
an agent. Each report costs a turn: the gate fails, the worker reads the log, edits one file, and the gate runs again.
The agent's attention goes to newlines instead of the change.

The pieces to fix these exist, but they are scattered:

- Formatters run as `fix = true` checks, but only in projects that wrote them into config. A fresh project's gate has no
  fixers at all.
- `docs index`, `docs generate`, `docs dates`, and `docs lint --fix` each rewrite one kind of file. `check` only warns
  or fails, and the final gate is the only place the generated checks run. A worker learns of drift last.
- The pre-commit snippets run `check --fast`, which reports and never rewrites.

`docs/llms.txt` is the worst case. Parallel lanes and stacked runs each regenerate it in their own worktree, and the
file is derived from every doc's front matter, so two branches that add a doc always conflict on it. An agent then
merges a generated file by hand, or reverts a line the generator should own. The parallel-phases ADR already noted this
and left it as a follow-up: every conflict costs an integration round.

```mermaid
flowchart LR
  WORKER[worker edits] --> GATE[gate / hook]
  GATE -->|reports drift| LOG[failure log]
  LOG --> AGENT[agent fixes by hand]
  AGENT --> GATE
  LANES[two lanes] -->|each regenerates| LLMS[llms.txt]
  LLMS -.->|merge conflict| AGENT
```

## Goals and non-goals

**Why now:** The loop above repeats on nearly every run, and every repeat spends tokens on work code does for free. It
is the cheapest quality win left: it moves work from the agent to the binary, which is the project's core rule.

**Success looks like:**

- One command, `good-vibes fix`, rewrites every mechanical drift the binary knows: derived docs files such as
  `llms.txt`, generated doc regions, ADR summaries, closed dates, and the project's configured formatters.
- Fix is idempotent, writes only files it owns or a configured formatter owns, and prints what it changed.
- The implement gate runs fix first by default, so the worker sees only failures that need thought.
- The pre-commit snippets run fix and restage what it changed.
- A merge that conflicts only on a derived file resolves by regenerating it, never by three-way merge or by hand.

**Non-goals:**

- Fixing anything that needs judgment: prose quality, summary wording beyond the existing one-sentence rewrite, design
  content, or test failures.
- Replacing a project's formatters. Fix runs the ones config names; it does not bring its own.
- Changing what `check` reports, or making `check` write files. Check stays read-only.
- A new merge driver or git configuration on the user's machine.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[worker edits] --> B2[gate reports drift]
    B2 --> B3[agent rewrites by hand]
    B3 --> B2
  end
  subgraph After
    A1[worker edits] --> A2["good-vibes fix"]:::new
    A2 --> A3[gate reports judgment only]
    A4[pre-commit hook] --> A2
    A5[lane merge conflict] --> A2
  end
  classDef new stroke-width:3px
```

Add `good-vibes fix` as the one place that rewrites mechanical drift. It gathers the fixers that already exist, the docs
index and type maps, generated regions, ADR summaries and dates, and the configured `fix = true` formatters, and runs
them in a fixed order with a short report. Then wire it in at three points: the implement gate runs it ahead of the
reading checks with no config needed, the pre-commit snippets run it and restage, and the lane and landing merges run it
when only derived files conflict, so `llms.txt` is rebuilt from the merged docs and never merged line by line.

**Why this way.** The binary already knows which drift has one right answer, so it should own the rewrite and leave the
agent only what needs thought. A single command beats more flags on each `docs` subcommand because hooks, the gate, and
merges all need the same set in the same order, and one name is easy to put in an agent prompt. Making `check --fix` was
rejected: check is the read-only contract that CI and `--fast` rely on, and a flag that writes would blur it. Resolving
`llms.txt` conflicts with a git merge driver was rejected because it needs per-machine setup that a worktree run and a
fresh clone do not have.

**Complexity is `medium`** because the work coordinates several seams: the existing docs fixers, the gate's fixing
checks, hook snippets, and integration, and the fix order must stay consistent across them.

**Risk is `medium`** because fix writes files unattended, and a wrong write is mostly caught by the next check or by
idempotence tests; the merge-conflict path touches git state, which unit tests model only partly.

**Architecture amendment.** `ARCHITECTURE.md` needs a line on `cli` and `docs`: `check` reports and stays read-only, and
`fix` is the one command that rewrites derived and mechanical files.

## Alternatives considered

- **Add `--fix` to `check`:** Fewer commands, but it makes the read-only gate and CI contract write files. Rejected for
  a separate `fix`.
- **Tell agents to run `docs index` and the formatters in the skills:** Costs prompt space and still depends on the
  agent remembering. Rejected: code should run what code can run.
- **A git merge driver for `llms.txt`:** Resolves the conflict at the source, but each clone needs setup that run
  worktrees skip. Rejected for regenerate-after-merge.
- **Stop committing `llms.txt`:** Removes the conflict, but the map is a read-first artifact for agents on a plain
  checkout, so it must exist in the tree. Rejected.
