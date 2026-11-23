# Phase 3: Phase 3: Give reviewers the lens guidance

## Done

### Task 5: Append review-stage lenses to the review context in `loadReviewPrompts`, update the override error to name lenses, and test the rendered task, handoff, and final prompts. Docs: add lenses to "Reviewer standards and prompts" in `docs/reference/config.md` and to `docs/concepts/orchestrated-runs.md`.

- `loadReviewPrompts` now loads lenses once, keeps the `review` stage, and appends each as a `### Lens: <title>` block
  with the "Judge the change against this lens" line and its guidance after the `review_context` files.
- The override guard still fires when `.Context` is missing, and its error now names what feeds the context:
  `implement.review_context`, the review lenses, or both.
- A broken guidance file stops the run at start with the `lens "<name>"` error.
- Tests render the task, handoff, and final reviewer prompts with a review lens, prove a design-only lens stays out and
  lens guidance follows the context files, and cover the error for each of the three templates with lenses alone.
- Docs: added review-stage lenses to "Reviewer standards and prompts" in `docs/reference/config.md` and to the reviewer
  prompt and final-gate passages in `docs/concepts/orchestrated-runs.md`.

### Task 6: Amend `ARCHITECTURE.md`: add a "Lenses" subsection under "Cross-cutting concerns" with a diagram of one lens feeding the scaffold, `check`, and reviewers, and add `lens` to the "Storage and read models" code map.

- Added a "Lenses" subsection under "Cross-cutting concerns" in `ARCHITECTURE.md` with a diagram of one lens feeding the
  scaffold, `check`, and the reviewer, handoff-reviewer, and final-reviewer prompts.
- Added `lens` to the "Storage and read models" code map, showing `config` feeding `lens` and `lens` feeding `cli` and
  `orchestrate`.

## Deviations

### Task 6

- The architecture doc caps each section at 10 prose lines. The new subsection heading and caption took the budget, so
  the existing Herdr paragraph was condensed from three wrapped lines to one without losing its main points.

## Open issues

### Task 5

- The review lens block is inside `.Context`, so it appears only on a reviewer's first turn, like `review_context`. A
  resumed turn does not repeat the guidance. That matches the design and the existing context behavior.

## Next-phase notes

### Task 5

- Phase 3's remaining task amends `ARCHITECTURE.md`; the review seam is now `lens.Load` in
  `orchestrate.loadReviewPrompts`, and `internal/lens` already sits where the planned diagram expects it.
- The docs budgets are tight: `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` are at their configured
  line limits, so the next doc addition needs room or a budget override.

## Files touched

- `ARCHITECTURE.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: no checks ran; skipped: lint (no matching files), test (no matching files), mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
