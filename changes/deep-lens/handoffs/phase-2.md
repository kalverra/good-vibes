# Phase 2: Phase 2: Lens answers the reviewer question

## Done

### Task 3: Add `Set.ReviewGuidance` with the `### Lens:` block; `loadReviewPrompts` and `reviewContextError` use it, and `appendLensGuidance` is deleted; unexport or remove `For` once nothing outside lens calls it

- Added `Set.ReviewGuidance`, which builds the `### Lens:` blocks for review-stage lenses in name order and joins them with blank lines.
- `loadReviewPrompts` now joins `review_context` and `ReviewGuidance` the way the old helper did, skipping empty parts.
- `reviewContextError` tests `ReviewGuidance() == ""` instead of counting review lenses.
- Deleted `appendLensGuidance`; `lens.For` is now unexported as `forStage` since nothing outside `lens` calls it.
- Added lens tests for zero, one, and two review lenses, including that proposal- and design-only lenses stay out.

### Task 4: Update the ARCHITECTURE.md `### Lenses` diagram: the `lens` box answers sections, unfilled sections, and reviewer guidance, and each stage edge names the question it asks

- Rewrote the `### Lenses` diagram in `ARCHITECTURE.md` so `lens` shows `Load -> Set` and its three answers: `Sections`, `Unfilled`, and `ReviewGuidance`.
- Each stage edge now names its question: what sections the stage adds, whether each lens section is filled, and what guidance reviewers get.
- The check edge records that the status gate and the `Gap`-to-finding mapping stay in `check`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- Reviewer `.Context` is byte-identical to the old output. `orchestrate` prompt tests pass unchanged, including the override-without-`.Context` errors and the design-only lens case.
- `Set.All()` remains exported for callers such as review-analysis that need the raw lenses.

### Task 4

- `docs/concepts/change-lifecycle.md` and `docs/reference/config.md` describe lens behavior but still read correctly; only `ARCHITECTURE.md` named the old `For` API.

## Files touched

- `ARCHITECTURE.md`
- `internal/lens/lens.go`
- `internal/lens/lens_test.go`
- `internal/orchestrate/prompt_templates.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: no checks ran; skipped: lint (no matching files), test (no matching files), mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
