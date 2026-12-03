# Design: Give each task worker the context it keeps re-reading

## Context

`lane.workerTurn` in `internal/orchestrate/lane.go` builds every task worker prompt. A fresh session gets the full
`renderWorker` prompt from `internal/orchestrate/prompt.go`. A live session whose last attempt failed only the gate gets
the short `renderGateFix` prompt, and a missing note gets `renderNoteFix`. A failed phase review gets `renderPhaseFix`.
`callHarness` then appends the `## If you need a person` section, which names a per-turn request path, so it always sits
last. The Herdr runner wraps the prompt in `<hc from="tNNN">`, and that sender id stays the same for the whole run.

`renderWorker` writes, in order:

```mermaid
flowchart LR
  T["# Task N: text"]:::var --> PH["## Phase: tasks,<br/>later ones hidden"]:::var --> R["## Rules"] --> N["## Task notes<br/>(names note path)"]:::var
  N --> C["## Checks<br/>(+ re-run rule after a failure)"]:::var --> E["## Earlier tasks"]:::var --> F["## Feedback"]:::var
  F --> P["## Proposal"] --> D["## Design<br/>(TrimDesign: no TODO)"] --> H["## Latest handoff"]
  classDef var fill:#fdd,stroke:#c33
```

Red sections change from one task to the next. The first byte after the wrapper already differs, so a provider's prefix
cache can only match the harness's system prompt.

Other facts the design relies on:

- `promptDocs` returns the design, proposal, and handoff only when the role's session is fresh. A continuing session
  gets empty strings, and `renderWorker` leaves those sections out.
- `change.TrimDesign` drops `## TODO` and `## Reviews`. The close-out prompt in `closeout.go` uses it too.
- `lane.taskBase()` is the run base for a sequential run and the lane base for a parallel lane. `cur().Checkpoints`
  holds every checkpoint commit in order. Checkpoints are refs, and the worktree's `HEAD` does not move.
- `gitx.Worktree.DiffSince` stages the whole tree before diffing. That is safe after a worker turn, but not before one.
  `ChangedBetweenTrees` reads two trees and never touches the index or the working tree.

## Approach

### Prompt order

`renderWorker` writes the parts that stay fixed for the run first and the per-task parts last. The task heading moves
from the top to the bottom.

```mermaid
flowchart LR
  subgraph fixed["Fixed for the run or lane"]
    I[intro line] --> R["## Rules"] --> N["## Task notes<br/>(no path)"] --> C["## Checks<br/>(list only)"] --> P["## Proposal"] --> D["## Design"]
  end
  subgraph phase["Fixed for the phase"]
    H["## Latest handoff"]
  end
  subgraph task["Per task"]
    TD["## TODO"]:::new --> E["## Earlier tasks in this phase"] --> W["## Working set"]:::new --> F["## Feedback from the last attempt"] --> CT["## Current task<br/>(text, note path)"]
  end
  fixed --> phase --> task --> B["## If you need a person"]
  classDef new fill:#dfd,stroke:#393
```

Moving per-task text out of the fixed sections:

- **Task notes.** The section keeps the note format but no longer names the path. `## Current task` names it.
- **Checks.** `renderChecks` loses its `failed` flag. The re-run rule ("re-run each failing check with
  `good-vibes verify <name>`") moves to the start of the feedback section, which only exists after a failure.
  `checksSection` and `finalChecksSection` keep their names. The final worker's re-run rule moves to the same place in
  its template.
- **Siblings.** The parallel-phases rule stays in `## Rules`. It is fixed for a lane, and each lane has its own session.

The intro line drops the task number. It reads:
`You are the worker for the change "<slug>" in the run worktree. The run worktree is the truth. Implement only the task under Current task.`

`renderPhaseFix` gets the same order: the fixed sections first, then the phase tasks, the reviewer feedback, and the
heading as `## Current fix`. `renderGateFix` and `renderNoteFix` are unchanged. They run in a live session, which
already caches its whole history.

Integration and final-worker prompts come from templates and run once or twice per run, so they keep their layout apart
from the re-run rule move.

### The TODO section

`workerPrompt` gets `Todo []change.Phase` in place of the single phase. `workerTurn` loads it through `l.loadTodo()`,
which re-reads the worktree design, so ticks are current. `renderTodo` writes every phase:

```markdown
## TODO

Tasks after the one marked `>` are context only. Do not implement them.

### Phase 1: Find ADRs through one resolver

- [x] Add `docs.Decisions` ...
- [x] Give `change.FileSource` a `List` ...

### Phase 2: File ADRs by area

- [x] Make `Place` read the area ...
> - [ ] Add `markdown.RewriteLinks` ...
- [ ] Docs: document ...
```

A phase in another lane's parallel group is listed with its heading and the line `(runs in another lane, off-limits)`,
with no tasks. The rule in `## Rules` stays the source of truth for siblings.

The design itself still drops the TODO through `TrimDesign`, so the plan appears once, in its own section. The
`TrimDesign` comment changes to say the prompt carries the TODO in its own section.

### Working set

The working set lists the files the run has changed so far, up to the last checkpoint, with line counts:

```markdown
## Working set

Files this run has changed so far. Read these first; earlier task notes say what changed in them.

- internal/docs/decisions.go (+182 −0, this phase)
- internal/docs/lint.go (+64 −3, this phase)
- internal/change/depends.go (+21 −40)
```

```mermaid
sequenceDiagram
  participant L as lane.workerTurn
  participant G as gitx.Worktree
  L->>L: fresh session? (promptDocs.Fresh)
  alt fresh
    L->>G: DiffStatBetweenTrees(taskBase, lastCheckpoint)
    G-->>L: []FileStat (path, added, removed)
    L->>G: ChangedBetweenTrees(phaseStartBase, lastCheckpoint)
    G-->>L: paths changed this phase
    L->>L: workingSet(stats, phasePaths, changeDir)
  else continuing
    L->>L: no working set (the session holds it)
  end
```

- The range runs from `taskBase()` to the last checkpoint commit, not from the phase start. Task 8 of `adr-area-folders`
  re-read files that phases 1 and 2 wrote. Files changed in the current phase are marked `this phase`, which keeps the
  proposal's phase focus.
- It reads trees only, never the index, so it is safe before a worker turn. A new
  `gitx.Worktree.DiffStatBetweenTrees(from, to string) ([]FileStat, error)` runs `git diff-tree -r --numstat -M`. Binary
  files report `-` counts, which become `bin`.
- The list leaves out the change folder (`changes/<slug>/`), because the prompt already carries the design and notes.
- Order: files changed this phase first, then the rest, each group by path. The list is capped at 40 lines, with a
  `- … and N more` line.
- With no checkpoint yet, or an empty list, the section is left out.
- A failed git call costs a `warning: working set: …` report and no section. It never stops the turn.

Line counts cost a few tokens and show the worker how big each change was, so it can tell a rewrite from a one-line
edit.

### Docs-only tasks

The `gv-design` skill source (`internal/templates/files/skills/design/SKILL.md`) and its installed copy
(`.agents/skills/gv-design/SKILL.md`) change the TODO rule. Docs go in the task that changes the behavior, including
glossary and architecture edits. A separate `Docs:` task is only for a rewrite large enough to need its own session,
such as restructuring a concept doc. The design scaffold (`internal/templates/files/design.md`) and its goldens drop the
`- [ ] Docs: update the doc this phase changes` line and change the comment to match. `docs/reference/change-files.md`
and `docs/concepts/change-lifecycle.md` say the same. The `Docs:` grammar and `Docs: none (reason)` keep working.

### Rejected options

- **Phase-scoped working set only.** The first task of each phase would get nothing, and that is where re-reading is
  worst.
- **Inlining file contents or patches.** This makes prompts much larger for files the worker may not need. Paths and
  counts let the worker choose.
- **Staging the tree with `DiffSince`.** This touches the index before a worker turn. Reading two checkpoint trees gives
  the same list with no side effects.
- **Showing only the current phase's tasks.** Workers read the whole TODO from `design.md` today, in 6 of 13 sessions of
  `adr-area-folders`.

## Verification

- Prefix test: render the fresh prompts for task 2 and task 3 of one phase with the same design and handoff. They are
  byte-equal up to `## TODO`, and the first difference comes after `## Latest handoff`.
- `renderWorker`: `## Current task` is the last section, and it holds the task text and the note path. No fixed section
  contains the global task number or the note path.
- TODO: done tasks show `[x]`, the current one is marked `>`, later tasks show in full under the context-only line, and
  a sibling phase shows only its heading and the off-limits line.
- Checks: the checks section is byte-equal whether or not the last attempt failed. After a gate failure, the re-run rule
  opens the feedback section, for both task and final workers.
- Working set, using a fixture repo with a run base and three checkpoint commits across two phases: the list matches
  `git diff --numstat`, files from this phase come first and are marked, the change folder is left out, a binary file
  shows `bin`, 45 files cap at 40 lines plus `… and 5 more`, and no checkpoint means no section.
- Working set safety: computing it leaves `git status --porcelain` and the index unchanged in a dirty worktree.
- Continuing sessions (gate fix, note fix, fix rounds) carry neither the TODO nor the working set. The existing
  `run_test.go` assertions on `## Design` and `## Earlier tasks in this phase` hold.
- Lanes: a parallel lane's working set starts from its lane base, and its TODO marks the sibling phases.
- Design scaffold goldens match. `good-vibes check` still accepts `Docs:` and `Docs: none (reason)` tasks.
- After merge, the next orchestrated run shows a first-step cache read above the harness system prompt size in
  `opencode.db`, and fewer pre-edit reads of `design.md`.
- `go test ./...`, `golangci-lint run ./...`, `rumdl check .`, and `good-vibes docs lint`.

## Risks

- **Workers start later tasks.** The full TODO shows them. The context-only line, the rule, and the closing
  `## Current task` all say otherwise. If it happens, the reviewer sees changes outside the task, and the task's diff
  grows. The fallback is to show later tasks as titles only, which is a change to `renderTodo` alone.
- **The task at the end gets less attention.** Models weigh the end of a prompt heavily, so the task as the last section
  should help. If workers drift anyway, a short task line can be added after the intro as well, at the cost of breaking
  the cache prefix.
- **Custom templates.** Final and integration overrides that render the old checks re-run text lose it. The template
  fields stay the same, and only the feedback text changes.
- **Stale counts.** The working set stops at the last checkpoint, so it never shows the current task's own edits after a
  resume. The worker reads the tree it is editing anyway.

## TODO

### Phase 1: Fixed parts first, with the full TODO

Complexity: medium (several prompt builders and fix paths must keep the off-limits rule and the short fix prompts right)

Risk: low (prompt text only, and the gate and reviewers still judge every task; render tests cover the output)

- [x] Reorder `renderWorker` and `renderPhaseFix` so the fixed sections come first and `## Current task` (or
      `## Current fix`) comes last with the task text and note path. Move the checks re-run rule into the feedback
      section for task and final workers. Replace the single phase with a `## TODO` section of every phase built by
      `renderTodo`, sibling phases as off-limits headings. Update the `TrimDesign` comment, the prompt tests, the prefix
      test, and the worker-prompt parts of `docs/concepts/orchestrated-runs.md` ("The loop" step 2 and "Worker sessions
      and prompt context").

### Phase 2: Working set

Parallel: context

Complexity: medium (adds a git read on the turn path and has to pick the right base for lanes, resumes, and the first
task)

Risk: low (a failed read only drops the section; fixture-repo tests check the list against git)

- [x] Add `gitx.Worktree.DiffStatBetweenTrees` and a `## Working set` section on fresh worker sessions: files from the
      lane base to the last checkpoint, with line counts, this phase's files first and marked, the change folder left
      out, capped at 40 lines, and a warning instead of a stop on error. Add `Working set` to `GLOSSARY.md` and describe
      the section in `docs/concepts/orchestrated-runs.md`.

### Phase 3: Docs go in the behavior task

Parallel: context

Complexity: low (wording in one skill, one scaffold, and two docs, following the existing pattern)

Risk: low (guidance and template text; golden tests and `check` cover the scaffold and grammar)

- [x] Change the `gv-design` skill source and its installed copy so docs go in the task that changes the behavior and a
  separate `Docs:` task is only for a large rewrite. Drop the `Docs:` line from the design scaffold and update its
  comment and goldens. Update `docs/reference/change-files.md` and `docs/concepts/change-lifecycle.md` to match.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
