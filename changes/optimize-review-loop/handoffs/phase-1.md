# Phase 1 handoff

## Done

- `internal/orchestrate/session.go`: `review()` and `reviewHandoff()` now send `r.prompts.context` only when the
  reviewer session key has no saved session. Resumed reviewer turns carry the task, diff, and verify output without the
  proposal, design, or review standards.
- `internal/orchestrate/prompts/reviewer.md`: forbids re-running test suites, linters, or check commands, citing the
  verification already run on the worktree. Adds a closing instruction to stop after writing the verdict file and not
  read it back.
- `internal/orchestrate/prompts/handoff-reviewer.md`: the same two instructions for handoff reviews.
- `internal/orchestrate/prompt_templates_test.go`: `TestReviewPromptsOmitContextOnResumedTurns` renders both reviewer
  templates with context present (first turn) and absent (resumed turn), asserting that the `## Review standards`
  section appears only on the first turn.
- `internal/orchestrate/review_test.go`: updated the wording assertion in `TestRenderWorkerAndReviewer` for the new
  prompt text and added checks for the verdict read-back ban.
- Docs: `docs/concepts/orchestrated-runs.md` describes first-turn-only review context and the tightened prompt
  instructions. `docs/reference/config.md` corrects the `implement.review_context` description, which claimed every
  prompt includes it.

## Deviations

- The design's Verification section names `internal/orchestrate/session_test.go`, while the phase TODO names
  `prompt_templates_test.go`. The latter lives in `package orchestrate` (internal), so it cannot use the
  `package orchestrate_test` run helpers (`startRun`, `fakeHarness`). The added test is therefore a template-level
  contract test, not an end-to-end resumed-session assertion.
- `docs/reference/config.md` was not named in the task, but its review-context claims were made false by this phase, so
  they were corrected with the same change.

## Open issues

- The new test pins template behavior but would not fail if `session.go` sent context on a resumed turn again. A
  run-level assertion belongs in `TestRunReviewerSessionsAreTaskScoped` in `internal/orchestrate/run_test.go` if
  stronger coverage is wanted.
- The design's compaction risk still stands: a phase-scoped reviewer session that compacts loses the standards text. The
  prompt still points at `design.md` on disk, and task-scoped sessions remain the default.
- The proposal mentions read-only reviewer permissions. The design does not specify a permission change and this phase
  did not make one; reviewers still run with `harness.Edit`, and the binary enforces the read-only rule by resetting
  worktree changes.

## Files touched

- `internal/orchestrate/session.go`
- `internal/orchestrate/prompts/reviewer.md`
- `internal/orchestrate/prompts/handoff-reviewer.md`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/review_test.go`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`

## Next-phase notes

- Phase 2 adds `shouldReviewHandoff`. `reviewHandoff()` already follows the new context rule, so a phase-scoped reviewer
  that skips or repeats handoff reviews keeps the same first-turn behavior.
- When handoff reviews become conditional, update the "Handoffs and commits" section of
  `docs/concepts/orchestrated-runs.md` to state which modes still run them.
- Full verify after this phase: `go test ./internal/orchestrate/` passes; `good-vibes docs lint` passes. `docs stale`
  still reports pre-existing warnings for `implement-sessions`, `herdr`, and `markdown`, unrelated to this change.

## Run log

- Mode: balanced
- Checkpoints: task-1, task-2, task-3, task-4
- Verify: passed
- Rounds used: 1 of 3
- Nits:
  - phase 1, task 2: Precise, consistent names (APOSD): in internal/orchestrate/prompts/reviewer.md:7, "(output above)"
    should be "(output below)" because the Verify output section appears below that instruction in the template.

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
