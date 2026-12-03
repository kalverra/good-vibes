---
slug: worker-task-context
status: implementing
created: "2026-12-02"
summary: A task worker's first prompt carries the phase's full task list and the files the phase has changed so far, with the parts that stay fixed for the run placed first so they cache.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-03T01:11:33Z"
area: orchestration
complexity: medium
risk: low
---

# Give each task worker the context it keeps re-reading

## Context

A worker conversation lives for one task. Every task starts a fresh agent that rebuilds its picture of the code before
it edits anything. That keeps context small and reviews clean, but the same reads repeat from task to task.

The last three runs (`adr-area-folders`, `commit-provenance`, `harness-folder-access`) had 26 task sessions on DeepSeek
Flash:

- Workers spent **24 of 121 minutes (20%)** and **$0.82 of $2.07 (40%)** before their first edit. They held about 56k
  tokens of context by then, and every later step in the session pays to carry it.
- Later tasks mostly re-read files earlier tasks had just read or written. The `adr-folder lint rule` task made 32 calls
  before its first edit, and 16 of the 21 files it read had been read earlier in the run. `docs_cmds.go` was read in 7
  of 13 sessions in one run.
- The prompt drops the design's `## TODO` and shows later tasks only as "(later task — do not implement)". Workers want
  the plan, so they `sed` the TODO back out of `design.md`. The design was re-read in 6 of 13 sessions in
  `adr-area-folders`.
- Docs-only tasks pay the full orientation for little work. `Amend Area and ADR glossary` ran one minute, and 16 of its
  34 tool calls came before its first edit.
- The prompt opens with the task title, then the phase, rules, checks, design, and handoff. Because the first bytes
  change every task, the provider's prefix cache matches only the harness's own system prompt (8–12k tokens). The 5–11k
  tokens of the prompt itself go in uncached every session.

Fresh sessions did not hurt quality: the final reviews found mistakes made inside one task, not context lost between
tasks. The cost is time and tokens, not correctness.

```mermaid
flowchart LR
  P[task prompt:<br/>task title first, design without TODO] --> W[fresh worker]
  W --> O[orientation:<br/>re-read TODO, ls, read files<br/>earlier tasks touched]
  O --> E[first edit]
  style O fill:#fdd,stroke:#c33
```

## Goals and non-goals

Every orchestrated task pays this cost, and the runs now record enough to measure it. The fix is cheap and keeps the
task-scoped sessions that keep quality high.

### Goals

- A worker sees the whole phase plan and where its task fits without reading `design.md`.
- A worker knows which files the phase has changed so far, so it reads those instead of searching for them.
- The prompt text that stays fixed for the whole run comes first, so a provider's prefix cache can serve it to every
  task session.
- Designs stop making docs-only tasks that pay a full orientation for a small edit.
- Success: orientation time per task and the design re-read rate drop in the next runs, with no rise in review findings.

### Non-goals

- Changing how long a worker conversation lives. Tasks still start fresh. Continuing a session across tasks is a
  separate experiment.
- Forking sessions from a primed base. Files read at the start go stale once earlier tasks edit them.
- The settle wait between turns. `settle-guard-background-work` covers it.
- Reviewer prompts. Reviewers already run lean and reuse one cached conversation across rounds.

## Decision

The binary already knows what the worker spends its first minute finding, so it puts that in the first prompt. Three
changes:

- **Full task list.** The prompt lists every task in the phase: earlier ones ticked, the current one marked, later ones
  in full text but still off-limits.
- **Working set.** The prompt names the files the phase has changed since it started, with a line count per file.
  Earlier task notes already say what was done; this says where to look.
- **Fixed parts first.** Rules, checks, and the design come first. The handoff, earlier task notes, working set, and
  task come last, in that order.

The `gv-design` guidance also changes: docs go in the task that changes the behavior, and the separate phase-end `Docs:`
task becomes a rare exception.

```mermaid
flowchart LR
  subgraph Before
    B1[task title] --> B2[phase: later tasks hidden] --> B3[rules, checks] --> B4[design without TODO] --> B5[handoff]
  end
  subgraph After
    A1[rules, checks] --> A2[design] --> A3[handoff] --> A4[earlier task notes] --> A5[full task list]:::new --> A6[working set]:::new --> A7[task]
  end
  classDef new fill:#dfd,stroke:#393
```

This beats the alternatives. Keeping one worker session per phase saves more reading, but context grows with every task
and the off-limits rule gets weaker. Forking from a primed session leaves stale file reads behind. Putting full files in
the prompt would make prompts much larger for reads the worker may not need. A file list costs a few hundred tokens and
lets the worker choose.

Complexity is `medium`: each change is local, but the prompt is built in several places (task, fix, phase fix, lane, and
resume turns), and each must keep the off-limits rule and the short fix prompts right. Risk is `low`: a mistake gives a
worse prompt rather than a broken tree, and the verify gate and reviewers still judge every task. Prompt-builder tests
cover the output directly.

No high-level doc needs an amendment: no module changes its responsibility, and no term is redefined.

## Before you accept

- **Later tasks in full text.** Showing later tasks in full gives context, but the worker may start on them early. The
  current prompt hides them for that reason. The design should check this against the next runs, and fall back to task
  titles if workers overreach.
- **Phase-end `Docs:` tasks.** Folding docs into the behavior task makes that task bigger. A docs task that rewrites a
  long concept doc may still be worth its own session.
