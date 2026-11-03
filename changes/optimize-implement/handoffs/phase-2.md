# Phase 2 handoff: session-aware prompts, default `reviewer_session`, and `Docs: none` fast-path

## Done

- Added `Task.IsDocsNone()` in `internal/change/todo.go`. It matches `Docs: none (...)` case-insensitively and requires
  a parenthesized reason, so the grammar check and the fast-path use the same rule.
- `runner.task` in `internal/orchestrate/run.go` approves `Docs: none` tasks directly after the task-start event. It
  reports `task N: ... (skipped: no docs needed)` and runs no worker, verify, or review turn. The task is still ticked
  and still gets its `task-N` checkpoint inside `r.approve`.
- Rewrote the four prompt builders in `internal/orchestrate/prompt.go`:
  - `writeSection` omits `## Proposal`, `## Design`, `## Latest handoff`, and the handoff variants when the body is
    empty.
  - `renderWorker` shows completed tasks and the active task, replaces later open task text with
    `(later task — do not implement in this turn)`, and tells the worker to run only targeted package tests.
  - `renderReviewer` states that the supplied diff and verify output are authoritative and tells reviewers not to run
    `git diff`, `git log`, `git status`, tests, or linters. The verdict instructions note wrapped findings.
  - `renderReviewer` and `renderHandoffReview` take a `DesignPath`; a resumed reviewer prompt points at `design.md`
    instead of inlining it.
- `internal/orchestrate/session.go` and `run.go` now send `Proposal`, `Design`, and `Handoff` only when the role's
  session is empty: `workerTurn`, `endPhase`, `review`, and `reviewHandoff`. Resumed reviewer turns still get the design
  path.
- Added `clearTaskReviewerSessions`, called from `approve`, so task-scoped reviewer conversations are removed once the
  task is approved and `state.json` keeps only active sessions.
- Changed the default `implement.reviewer_session` to `"task"` in `internal/config/defaults.toml` and documented it.
- Tests: added `TestTaskIsDocsNone`, `TestRenderOmitsResumedContext`, `TestRenderWorkerRedactsLaterTasks`,
  `TestRunSkipsDocsNoneTasks`, `TestRunSendsStaticDocsOnFirstSessionTurn`, and `TestRunReviewerSessionsAreTaskScoped`.
  Updated `TestRenderWorkerAndReviewer`, the `runDesign` call-count assertions, and `TestLoadDefaults`.
- Docs: updated `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` for the new default, first-turn-only
  context, and automatic `Docs: none` approval.

## Deviations

- Task 5 did not name the reviewer design-path line, but the design's approach requires it. Added `DesignPath` to
  `reviewerPrompt` and `handoffReviewPrompt` there and wired it in Task 6.
- Task 6 did not name session cleanup, but design approach 3 requires it. Added `clearTaskReviewerSessions` and called
  it from `approve`.
- Verification names `TestRenderWorkerAndReviewer` for the new prompt coverage. Kept that test and split the new cases
  into the two focused tests above rather than growing one fixture.

## Open issues

- The proposal's decision 3 also says to drop the end-of-phase reviewer check when `reviewer_session = "task"` in
  `simple` or `balanced` modes. The design approach and Phase 2 tasks do not include that step, so handoff reviews still
  run for every phase. With task-scoped sessions, a handoff review uses a fresh conversation keyed by
  `reviewer-<n>-t<task count + 1>`. If the cost of the handoff check matters, add it as a separate change.
- `go run ./cmd/good-vibes docs lint` and `check` still fail in this environment from the user config's unknown
  `implement.review_context` key. Running both with a temporary `XDG_CONFIG_HOME` passes, which is how Phase 2 verified
  the docs.

## Files touched

- `internal/change/todo.go`
- `internal/change/todo_test.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`
- `internal/config/defaults.toml`
- `internal/config/config_test.go`
- `docs/reference/config.md`
- `docs/concepts/orchestrated-runs.md`
- `changes/optimize-implement/handoffs/phase-2.md` (this file)

## Next-phase notes

- The full change is implemented. Run the verification from the design, then write the close-out.
- `writeSection` and `writeDesignPath` live in `prompt.go`; reuse them if another prompt gains optional context.
- Keep the split between the raw design body used for tick reversion and the possibly-empty body sent to a resumed
  prompt. `workerTurn` and `endPhase` depend on it.
- `clearTaskReviewerSessions` keys off `r.run.Task`, which is phase-local. Do not reuse it for handoff sessions: those
  use the task count plus one by construction.
- The `runDesign` fixture has two `Docs: none (test)` tasks. Any new test that counts worker or reviewer calls must
  account for both being skipped.

## Run log

- Mode: balanced
- Checkpoints: task-4, task-5, task-6, task-7, task-8
- Verify: passed
- Rounds used: 1 of 3

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
