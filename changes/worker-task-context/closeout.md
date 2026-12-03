# Close-out

## Overview

A fresh task worker prompt now leads with everything fixed for the run or lane and ends with the task itself. The
worker no longer needs to read `design.md` for the plan or search for files earlier tasks touched.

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
- **Harder:** the full TODO gives workers sight of work they must not do, so the off-limits rule now carries more
  weight in review.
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
- **Staging the tree with `DiffSince`.** That touches the index before a worker turn. Reading two checkpoint trees
  gives the same list with no side effects.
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

- Measure the next orchestrated run against the baseline (24 of 121 minutes and $0.82 of $2.07 spent before first
  edit): first-step cache read in `opencode.db`, pre-edit `design.md` reads, and orientation time per task.
- Watch the next two or three runs for edits outside `## Current task`. If workers start later tasks, switch later
  tasks to titles only in `renderTodo`.
- Add a test that pins the re-run rule in the phase-fix and integration prompts, since the shared-helper change reached
  paths the plan did not name.
- Trim `docs/concepts/orchestrated-runs.md` or split out a run-loop reference before adding more, because the concept
  doc now sits at a raised 1305-line cap.
