# Phase 2 handoff

## Done

- `internal/orchestrate/run.go`: added `shouldReviewHandoff()`. It returns false when the run has no reviewers, and
  false in the `simple` or `balanced` modes when `implement.reviewer_session = "task"`. It returns true for every other
  mode and session pairing.
- `endPhase()` now guards the `reviewHandoff()` call, the `## Reviewer check` append, and the handoff nit collection
  with `shouldReviewHandoff()`. The worker handoff, run log, phase checkpoint re-snapshot, and save still run.
- `internal/orchestrate/run_test.go`: added `TestRunHandoffReviewCriteria`, a table test covering `simple` and
  `balanced` with task-scoped reviewers (skipped), `simple` and `balanced` with phase-scoped reviewers (kept), and
  `intense` with task-scoped reviewers (kept). Each case checks the handoff reviewer count, that all real tasks are
  still reviewed, and that `## Reviewer check` appears only when handoff reviews ran. Extracted `startRunMode` so tests
  can pick a mode; `startRun` still starts a balanced run.
- Docs: `docs/concepts/orchestrated-runs.md` describes the skip rule, the combinations that still review handoffs, and
  what a skipped handoff file contains.

## Deviations

- The design named a `careful` mode, but no such preset exists. The presets are `simple`, `balanced`, `intense`, and
  `extreme`. The design's Approach section now names `intense`, `extreme`, and custom modes instead.
- Three existing tests assumed balanced always reviewed handoffs. `TestRunApprovesEveryTask` and
  `TestRunFollowsPhaseRosterWithoutPicking` now set `ReviewerSession = "phase"` so they keep their handoff coverage.
  `TestRunIncludesReviewContext` keeps the task-scoped default and now asserts that no handoff review runs.
- `TestRunHandoffReviewCriteria` gives the `simple` preset a reviewer through an `implement.modes.simple` overlay. The
  stock `simple` mode has no reviewers, so without an overlay the empty lineup, not the mode check, would cause the
  skip.

## Open issues

- The skip is keyed on the exact mode name. A custom mode that extends `balanced` has its own name, so it still reviews
  handoffs. That matches the design's "explicit configuration keeps handoff reviews" intent, but it is easy to miss.
- `simple` only skips a review that would have happened anyway, because its default lineup has no reviewers. The rule
  matters when `--reviewer` or a custom overlay adds reviewers to `simple`.
- Handoff reviewer turns still run outside task spend tracking. Phase 3 owns that accounting.

## Files touched

- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `docs/concepts/orchestrated-runs.md`
- `changes/optimize-review-loop/design.md` (the `careful` mode correction)

## Next-phase notes

- Phase 3 extends `Checkpoint` in `internal/orchestrate/state.go` and `taskTotals` in
  `internal/orchestrate/task_totals.go`, then records worker handoff usage in `endPhase()`.
- The handoff worker turn sits before the `shouldReviewHandoff()` block, so token and cost recording for it should wrap
  `runWorker()` directly and not depend on whether reviewers run.
- Existing checkpoints have no token fields; the new JSON fields are `omitempty`, so old `state.json` files still load.
- Full verify after this phase: `go test ./internal/orchestrate/` passes; `golangci-lint run ./internal/orchestrate/...`
  reports 0 issues; `good-vibes docs lint` passes. `good-vibes check` still warns about the pre-existing stale docs
  (`implement-sessions`, `herdr`, `markdown`).

## Run log

- Mode: balanced
- Checkpoints: task-5, task-6, task-7
- Verify: passed
- Rounds used: 1 of 3
- Nits:
  - phase 1, task 2: Precise, consistent names (APOSD): in internal/orchestrate/prompts/reviewer.md:7, "(output above)"
    should be "(output below)" because the Verify output section appears below that instruction in the template.

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
