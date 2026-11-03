# Phase 2 handoff: Trivial-diff review skip

## Done

- Added `shouldSkipReview(diff string) bool` in `internal/orchestrate/session.go`. `review()` calls it with the passing
  verify result, so the rule applies to both task and phase cadence.
- The rule skips when every changed path is a `*_test.go` file, lives under `test/`, lives under `docs.root`, or lives
  in the change folder. The change folder counts as docs because task approvals tick the design there.
- `diffPaths` reads the `---` and `+++` headers plus rename lines, so added, deleted, renamed, quoted, and
  mnemonic-prefixed paths all resolve to project paths.
- A skipped review logs `review skipped: tests and docs only` and returns no verdicts. Task cadence approves the task;
  phase cadence approves the phase and continues to the handoff without starting a fix round.
- Added `EventReviewSkipped`. The dashboard advances the pipeline past review, logs the skip, counts it, and shows
  `reviewers · N skipped` in the review chip.
- Added tests for test-only, docs-only, mixed, deleted, renamed, and code diffs; task and phase cadence skips; a mixed
  diff that still gets a review; and the dashboard skip event and count.
- Documented the skip rule under Review cadence in `docs/concepts/orchestrated-runs.md`.

## Deviations

- `shouldSkipReview` treats the change folder (`changes/<slug>/`) as docs. Without it, phase review could never skip:
  every task approval ticks `design.md`, which would otherwise be a non-test, non-doc changed path in every phase diff.
  The design's skip section now says this.
- `diffPaths` works from the file-header window instead of `diff --git` lines. This handles paths with spaces and the
  `c/` and `i/` mnemonic prefixes this repo's git config produces.
- The dashboard count appears in the review chip label rather than as a separate counter row.

## Open issues

- Phase 3 is still pending: `runVerify()` writes `verify-r<round>.log`, so task and phase-fix verifies in the same round
  can overwrite one another. The targeted-test worker rule is already present in `renderWorker` and `renderPhaseFix`.
- Phase 4 has not started. The TODO parser still requires a `Docs:` task, and the design skill still describes
  horizontal task splits.
- The skip rule treats any change-folder edit as docs. A phase that only edits the proposal, design, or handoffs gets no
  code review. That matches the tests-and-docs-only intent, but it means change notes alone never reach a reviewer.
- A skipped phase review still runs the handoff turn and follows the usual handoff review rules.

## Files touched

- `internal/orchestrate/session.go`
- `internal/orchestrate/event.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`
- `docs/concepts/orchestrated-runs.md`
- `changes/review-cadence/design.md`

## Next-phase notes

- Phase 3 can name verify logs by phase and task without touching the skip rule. Keep `renderPhaseFix` guidance aligned
  with `renderWorker` as the worker rules change.
- Phase 4 will let test fixtures drop `Docs: none` tasks. The skip tests currently use those tasks to end phases, so
  update them when the parser allows a phase without a docs task.
- The dashboard skip event jumps to the approved stage. Revisit that mapping if a later pipeline stage lands between
  review and approval.

## Run log

- Mode: balanced
- Checkpoints: task-5, task-6
- Verify: passed
- Rounds used: 1 of 3
