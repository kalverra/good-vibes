# Task 5 notes

## Done

- `loadReviewPrompts` now loads lenses once, keeps the `review` stage, and appends each as a `### Lens: <title>` block
  with the "Judge the change against this lens" line and its guidance after the `review_context` files.
- The override guard still fires when `.Context` is missing, and its error now names what feeds the context:
  `implement.review_context`, the review lenses, or both.
- A broken guidance file stops the run at start with the `lens "<name>"` error.
- Tests render the task, handoff, and final reviewer prompts with a review lens, prove a design-only lens stays out and
  lens guidance follows the context files, and cover the error for each of the three templates with lenses alone.
- Docs: added review-stage lenses to "Reviewer standards and prompts" in `docs/reference/config.md` and to the reviewer
  prompt and final-gate passages in `docs/concepts/orchestrated-runs.md`.

## Deviations

None.

## Open issues

- The review lens block is inside `.Context`, so it appears only on a reviewer's first turn, like `review_context`. A
  resumed turn does not repeat the guidance. That matches the design and the existing context behavior.

## Next-phase notes

- Phase 3's remaining task amends `ARCHITECTURE.md`; the review seam is now `lens.Load` in
  `orchestrate.loadReviewPrompts`, and `internal/lens` already sits where the planned diagram expects it.
- The docs budgets are tight: `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` are at their configured
  line limits, so the next doc addition needs room or a budget override.

## Commit

Give reviewers the repo's lens guidance

Reviewers saw review_context files but not the lenses a repo declares for review, so a threat model or similar standard
reached proposals, designs, and check but never the person judging the work. The prompt now carries each review-stage
lens in .Context, and an override that drops the context names the lenses it skipped.
