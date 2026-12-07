# Phase 2 fix note

## Done

- `promptSet.context` is gone. One `contextFor(stack)` method composes the standards plus lens guidance, and both the load-time `.Context` guards and `lane.reviewContext` call it.
- The stack has one cache again: a reload writes `r.prompts.stack` and `r.prompts.stackRev`, and the duplicate lane fields and second lookup are deleted.
- `## Review files` moved after the stable sections in `reviewer.md` and `handoff-reviewer.md`, so a diff-dependent block no longer splits the proposal and design text; a test pins the order.
- New task and final review tests cover the `packet.Paths()` wiring. The task test edits `internal/a/REVIEW.md` in the worktree and asserts the prompt holds the base text and omits `internal/b`.
- The handoff test now shares `newRulesLane` and `captureReviewer` helpers with the new tests instead of repeating the repo and adapter setup.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- `good-vibes standards` can read `review.Load` directly; the lane cache is only for a base that moved after prompt load.
- A new configurable reviewer prompt template needs a label and `.Rules` check in `loadReviewPrompts`'s `ruleChecks` slice, plus its compile field.

## Commit

refactor(review): give review context one source

The reviewer context was composed twice and the stack was cached in two places, so the prompt set could drift from what reviewers actually got. One method and one cache slot keep the standards and their guard in step.
