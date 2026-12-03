---
slug: worker-task-context
run: 20261203-141043-worker-task-context
outcome: done
generated: 2026-12-03T18:18:27Z
---

# Run summary: worker-task-context

## Outcome

- Status: done
- Branch: worker-task-context
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 25m5s
- Cost: $0.71
- Fresh input tokens: 379856
- Cache read tokens: 17690882
- Cache write tokens: 100108
- Output tokens: 99414

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 927973 | $0.39 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 17342287 | $0.33 |

## Phases

### Phase 1: Fixed parts first, with the full TODO

Tasks:

- [x] Reorder `renderWorker` and `renderPhaseFix` so the fixed sections come first and `## Current task` (or `## Current fix`) comes last with the task text and note path. Move the checks re-run rule into the feedback section for task and final workers. Replace the single phase with a `## TODO` section of every phase built by `renderTodo`, sibling phases as off-limits headings. Update the `TrimDesign` comment, the prompt tests, the prefix test, and the worker-prompt parts of `docs/concepts/orchestrated-runs.md` ("The loop" step 2 and "Worker sessions and prompt context").

Phase totals: 1 checkpoints, 11m36s, $0.20, 11525293 input / 60266 output / 11325990 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Reorder `renderWorker` and `renderPhaseFix` so the fixed sections come first and `## Current task` (or `## Current fix`) comes last with the task text and note path. Move the checks re-run rule into the feedback section for task and final workers. Replace the single phase with a `## TODO` section of every phase built by `renderTodo`, sibling phases as off-limits headings. Update the `TrimDesign` comment, the prompt tests, the prefix test, and the worker-prompt parts of `docs/concepts/orchestrated-runs.md` ("The loop" step 2 and "Worker sessions and prompt context").

- Fresh worker prompts lead with the sections fixed for the run or lane and end with `## Current task`, which names the task and its note path.
- `## TODO` lists every phase, marks the current task with `>`, keeps later tasks as context, and shows sibling phases as off-limits headings. Fix rounds omit it because their session already holds the plan.
- The checks re-run rule now opens the feedback section for task, gate-fix, phase-fix, final, and integration prompts, so the checks section is byte-stable across attempts.
- `TrimDesign`'s comment, the prompt tests, a new prefix test, and the worker-prompt parts of `docs/concepts/orchestrated-runs.md` all match the new order.

### Phase 2: Working set

Tasks:

- [x] Add `gitx.Worktree.DiffStatBetweenTrees` and a `## Working set` section on fresh worker sessions: files from the lane base to the last checkpoint, with line counts, this phase's files first and marked, the change folder left out, capped at 40 lines, and a warning instead of a stop on error. Add `Working set` to `GLOSSARY.md` and describe the section in `docs/concepts/orchestrated-runs.md`.

Phase totals: 1 checkpoints, 8m40s, $0.08, 3911484 input / 20434 output / 3818614 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `gitx.Worktree.DiffStatBetweenTrees` and a `## Working set` section on fresh worker sessions: files from the lane base to the last checkpoint, with line counts, this phase's files first and marked, the change folder left out, capped at 40 lines, and a warning instead of a stop on error. Add `Working set` to `GLOSSARY.md` and describe the section in `docs/concepts/orchestrated-runs.md`.

- `gitx.Worktree.DiffStatBetweenTrees` reads two trees with `diff-tree --numstat -M` and returns `[]gitx.FileStat` with added, removed, and binary facts, without touching the index or worktree.
- Fresh worker prompts carry `## Working set` between earlier task notes and feedback: files from the lane base through the last checkpoint, this phase's files first and marked, the change folder left out, and the list capped at 40 files with an `… and N more` line.
- A missing checkpoint or empty list leaves the section out; a failed git read reports `warning: working set: …` and never stops the turn.
- `Working set` is in `GLOSSARY.md`, and `docs/concepts/orchestrated-runs.md` describes the section in the first-turn context list.

### Phase 3: Docs go in the behavior task

Tasks:

- [x] Change the `gv-design` skill source and its installed copy so docs go in the task that changes the behavior and a separate `Docs:` task is only for a large rewrite. Drop the `Docs:` line from the design scaffold and update its comment and goldens. Update `docs/reference/change-files.md` and `docs/concepts/change-lifecycle.md` to match.

Phase totals: 2 checkpoints, 4m11s, $0.42, 2549818 input / 14318 output / 2395022 cache read / 100108 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Change the `gv-design` skill source and its installed copy so docs go in the task that changes the behavior and a separate `Docs:` task is only for a large rewrite. Drop the `Docs:` line from the design scaffold and update its comment and goldens. Update `docs/reference/change-files.md` and `docs/concepts/change-lifecycle.md` to match.

- The `gv-design` skill source and its installed copy now put doc updates in the task that changes the behavior, including glossary and architecture edits, and reserve a separate `Docs:` task for a rewrite large enough to need its own session.
- The design scaffold drops the `- [ ] Docs: update the doc this phase changes` line, its TODO comment states the new rule, and both scaffold goldens match.
- `TestStatus` now expects the scaffold's single task.
- `docs/reference/change-files.md` and `docs/concepts/change-lifecycle.md` say the same, and the reference example shows docs folded into a behavior task plus a `Docs:` task for a concept rewrite.
- The `Docs:` grammar and `Docs: none (reason)` still work unchanged.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/guides/agent-access.md — still true: it describes `guide`, skill stubs, and install folders. It says nothing about when a `Docs:` task is added, and the skill change only touches the design skill's TODO rule. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the `cli_test.go` edit only changes the `status` task count for the scaffold (0/2 to 0/1). The doc's `status` JSON example uses its own sample design, and its `Docs:` mentions describe the check rule, which is unchanged. (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — still true: it covers the run record, blockers, checkpoints, and the `## If you need a person` section. That section still ends every prompt, because `callHarness` appends it after the reordered prompt. It has no text on prompt section order, the checks re-run rule, or a working set. (claude@claude-sonnet-5-5)
