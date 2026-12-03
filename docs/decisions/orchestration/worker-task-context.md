---
id: adr-worker-task-context
title: Give each task worker the context it keeps re-reading
type: decision
summary: A task worker's first prompt carries the phase's full task list and the files the phase has changed so far, with the parts that stay fixed for the run placed first so they cache.
area: orchestration
touched:
    - .agents/skills/gv-design
    - GLOSSARY.md
    - internal/change
    - internal/cli
    - internal/gitx
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/templates/files
    - internal/templates/files/skills/design
    - internal/templates/testdata
related:
    - agent-access
    - change-files
    - change-lifecycle
    - commands
    - config
    - glossary
    - orchestrated-runs
    - run-state
closed: "2026-12-03"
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

## Overview

A fresh task worker prompt now leads with everything fixed for the run or lane and ends with the task itself. The worker
no longer needs to read `design.md` for the plan or search for files earlier tasks touched.

```mermaid
flowchart TB
  subgraph fixed["Fixed for the run or lane — stable prefix"]
    R["Rules"] --> C["Checks"] --> P["Proposal"] --> D["Design without TODO"]
  end
  D --> H["Latest handoff"]
  H --> T["TODO — every phase,<br/>current task marked >"]:::new
  T --> E["Earlier task notes"]
  E --> W["Working set — files through<br/>last checkpoint, 40 max"]:::new
  W --> F["Feedback"]
  F --> CT["Current task — text and<br/>note path, last"]
  CT --> I["Worker implements one task"]
  classDef new fill:#dfd,stroke:#393
```

Shipped alongside the prompt order:

- `## TODO` lists every phase. Done tasks show `[x]`, the current one carries `>`, later tasks appear in full under a
  context-only line, and sibling phases appear as off-limits headings with no tasks.
- `## Working set` lists files changed from the lane base to the last checkpoint, with added and removed counts, this
  phase's files first and marked. It stops at 40 files, leaves out the change folder, and warns rather than fails when
  the git read breaks.
- The checks re-run rule moved into the feedback section, so the checks section is byte-stable across attempts. A
  review-only finding no longer tells a worker to re-run checks that already passed.
- The `gv-design` skill, its installed copy, the design scaffold, and the goldens now put doc edits in the task that
  changes the behavior. A separate `Docs:` task is reserved for a rewrite that needs its own session.

## Consequences

- **Easier:** fresh workers see the whole plan and the files already touched without reading `design.md` or searching
  the tree. The fixed prompt prefix can now be served from a provider's prefix cache on every task session.
- **Easier:** checks text no longer changes after a failure, so a prompt diff shows only what actually changed.
- **Easier:** doc updates ride with the behavior change, so phases need fewer docs-only sessions that pay a full
  orientation for a small edit.
- **Harder:** prompts carry more text per task (the full TODO plus the working set), and any edit to a fixed section
  invalidates the cached prefix for every later task in the run or lane.
- **Harder:** the full TODO gives workers sight of work they must not do, so the off-limits rule now carries more weight
  in review.
- **Revisit:** the 40-file working-set cap and the choice to show later tasks in full text, both of which need evidence
  from real runs before they settle.

## Alternatives considered

- **One worker session per phase.** It would save more reading, but context grows with every task and the off-limits
  rule weakens as the session ages. Rejected; task-scoped sessions kept quality high.
- **Forking from a primed session.** Files read at the start go stale once earlier tasks edit them. Rejected.
- **Inlining file contents or patches in the prompt.** Prompts would grow sharply for files the worker may never read.
  Paths plus line counts let the worker choose.
- **A phase-scoped working set only.** The first task of each phase would get nothing, and that is where re-reading is
  worst. The list starts at the lane base instead.
- **Staging the tree with `DiffSince`.** That touches the index before a worker turn. Reading two checkpoint trees gives
  the same list with no side effects.
- **Showing only the current phase's tasks.** Workers were already reading the whole TODO out of `design.md` (6 of 13
  sessions in `adr-area-folders`), so hiding it did not work.

## Implementation notes

- The checks re-run rule lived in a shared helper, so removing its `failed` flag also took the rule from phase-fix and
  integration prompts, not just task and final ones as planned. Those prompts now carry the rule in their feedback and
  verify-problem blocks so no path lost it.
- The new doc prose did not fit `docs/concepts/orchestrated-runs.md` at its 1295-line budget. The existing override is
  now 1305 lines, with the working set named in its reason.
- The working set reads committed checkpoints only. It never shows the current task's edits after a resume or any
  uncommitted work, and a run with no checkpoint yet gets no section. A failed git read reports
  `warning: working set: …` and continues.
- Lists over the cap end with `- … and N more`, so very large runs hide later paths. The change folder is excluded, and
  binary files report `bin` instead of counts.
- Custom final or integration templates that render the old checks text keep their fields but lose the re-run rule.
  Sibling phases in `## TODO` show only a heading and the off-limits line, so `## Rules` remains the enforcement point.

## Follow-ups

- Measure the next orchestrated run against the baseline (24 of 121 minutes and $0.82 of $2.07 spent before first edit):
  first-step cache read in `opencode.db`, pre-edit `design.md` reads, and orientation time per task.
- Watch the next two or three runs for edits outside `## Current task`. If workers start later tasks, switch later tasks
  to titles only in `renderTodo`.
- Add a test that pins the re-run rule in the phase-fix and integration prompts, since the shared-helper change reached
  paths the plan did not name.
- Trim `docs/concepts/orchestrated-runs.md` or split out a run-loop reference before adding more, because the concept
  doc now sits at a raised 1305-line cap.

## Docs checked

- docs/guides/agent-access.md — still true: it describes `guide`, skill stubs, and install folders. It says nothing
  about when a `Docs:` task is added, and the skill change only touches the design skill's TODO rule.
  (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the `cli_test.go` edit only changes the `status` task count for the scaffold
  (0/2 to 0/1). The doc's `status` JSON example uses its own sample design, and its `Docs:` mentions describe the check
  rule, which is unchanged. (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — still true: it covers the run record, blockers, checkpoints, and the
  `## If you need a person` section. That section still ends every prompt, because `callHarness` appends it after the
  reordered prompt. It has no text on prompt section order, the checks re-run rule, or a working set.
  (claude@claude-sonnet-5-5)
