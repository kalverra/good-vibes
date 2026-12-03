# Phase 1: Phase 1: Fixed parts first, with the full TODO

## Done

### Task 1: Reorder `renderWorker` and `renderPhaseFix` so the fixed sections come first and `## Current task` (or `## Current fix`) comes last with the task text and note path. Move the checks re-run rule into the feedback section for task and final workers. Replace the single phase with a `## TODO` section of every phase built by `renderTodo`, sibling phases as off-limits headings. Update the `TrimDesign` comment, the prompt tests, the prefix test, and the worker-prompt parts of `docs/concepts/orchestrated-runs.md` ("The loop" step 2 and "Worker sessions and prompt context").

- Fresh worker prompts lead with the sections fixed for the run or lane and end with `## Current task`, which names the task and its note path.
- `## TODO` lists every phase, marks the current task with `>`, keeps later tasks as context, and shows sibling phases as off-limits headings. Fix rounds omit it because their session already holds the plan.
- The checks re-run rule now opens the feedback section for task, gate-fix, phase-fix, final, and integration prompts, so the checks section is byte-stable across attempts.
- `TrimDesign`'s comment, the prompt tests, a new prefix test, and the worker-prompt parts of `docs/concepts/orchestrated-runs.md` all match the new order.

## Deviations

### Task 1

- The task named task and final workers for the re-run rule move. Removing `failed` from `checksSection` also took the rule from the phase-fix and integration prompts, so their feedback and verify-problem blocks now carry it instead of losing it.

## Open issues

None.

## Next-phase notes

### Task 1

- Add `## Working set` between earlier task notes and feedback, and load it only when `promptDocs.Fresh`, the same gate the TODO uses.
- `docs/concepts/orchestrated-runs.md` is at its 1295-line concept budget after this edit. Phase 2's working-set prose must replace existing lines or add a budget override with a reason.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/done-file-turns.md`
- `internal/change/design.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-worker.md`
- `internal/orchestrate/prompts/integration.md`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint reused, markdown 100ms, test reused, tidy reused, docs 400ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
