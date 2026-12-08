# Phase 1: Phase 1: Persist per-scope review state and wire follow-up rounds

## Done

### Task 1: Add `ReviewState` (`Rounds`, `Reviewed`, `Findings`, `Verdicts`) and `FollowUps` to…

- Added `ReviewState` (`Rounds`, `Reviewed`, `Findings`, `Verdicts`) and `Cursor.Review` plus `Cursor.FollowUps` in `internal/orchestrate/state.go`, with a clone method for saved lane snapshots.
- Cleared `Cursor.Review` on task approval, on phase-review approval, and in `beginPhase`; `Cursor.FollowUps` stays for the whole lane.
- Cloned `Review` and `FollowUps` in `cloneLaneState`, so a group lane snapshot never shares those slices with the live lane.
- Generalized `finalFollowUp` into `reviewFollowUp` and added a `FollowUp` field to `reviewerPrompt`; the final gate's behavior is unchanged.
- Added state round-trip, resume/ClearHerdrSessions, group-clone, `beginPhase`, and task-approval reset tests.

### Task 2: Build `-fix` follow-up diff packets from `Cursor.Review.Reviewed` in…

- Every task and phase review round now records `Rounds`, the judged `Reviewed` tree, blocked `Findings`, and `Verdicts` on `Cursor.Review`; task approval, phase-review approval, and `beginPhase` clear it.
- `reviewFollowUpContext` builds a `<stem>-fix` packet from the prior reviewed tree, and `reviewerPrompt` receives the shared `reviewFollowUp` struct.
- `prompts/reviewer.md` renders `## Follow-up round` after `## Verify`, naming the prior verdict files and findings and asking the reviewer to confirm each fix against the fix-only diff.
- `docs/concepts/orchestrated-runs.md` documents task and phase follow-up rounds across resumes.
- New run tests cover task and phase round-2 prompts, fix-only packets, a cleared-reviewer-session resume that continues `Rounds`, and a clean round-1 reset on the next task.

## Deviations

### Task 2

- `recordReview` records the state on the cursor but does not save it itself. Saving there emitted an extra `state` event and broke the round-trace goldens; the round loop's existing save after a rejection or approval persists the same state.
- The reviewed-tree read costs two git processes per review, so `runGitBudget` moved from 66 to 70. The design requires `worktree.Tree()` for `Reviewed`.

## Open issues

### Task 1

- Nothing records `Cursor.Review` during a run yet: `lane.review` still returns only verdicts, and `reviewer.md` does not render `.FollowUp`. Until the next task wires those, a resume has no review history to preserve.

### Task 2

- No late-round narrowing yet: every review finding is recorded as blocking, deferred findings do not reach `Cursor.FollowUps`, and `feedback.md` still lists every finding.
- Close-out and summary still read only final-gate follow-ups until Phase 2 and Phase 3 wire task and phase follow-ups through `Run.AllFollowUps()`.

## Next-phase notes

### Task 1

- Record `Rounds`, `Reviewed` (`worktree.Tree()`), `Findings`, and `Verdicts` (verdict file paths) after each task and phase review, then use cumulative `Review.Rounds` rather than `Cursor.Round` across resumes.
- Add the `reviewFollowUpContext` helper in `lane.go` and render `## Follow-up round` in `prompts/reviewer.md` after `## Verify`, so the stable sections keep the cached prefix.
- The `reviewFollowUp` type and the `reviewerPrompt.FollowUp` field are already in place; only the context builder and template section remain.

### Task 2

- Move the findings split into the task review callback and the phase review callback: call `Policy.splitReviewFindings(gateFindings(verdicts, nil), cur.Review.Rounds)` after the round is recorded, keep only blocking findings in `Review.Findings`, and append the rest to `Cursor.FollowUps`.
- Filter `reviewOutcome.verdicts` down to blocking issues before `fileFeedback`, and tick each phase reviewer whose remaining blocking issues are empty so `## Reviews` has no stale unticked box.
- Use the cumulative `Review.Rounds` for the cutoff; it already survives a resume while `Cursor.Round` resets.
- Keep `recordReview` free of an immediate save unless the golden traces are updated deliberately.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/release/release-signing.md`
- `internal/orchestrate/budget_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompts/reviewer.md`
- `internal/orchestrate/review_followup_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/turn_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 2.3s, lint 10.2s, markdown 100ms, test 1m26.8s, test-runs 1m49.9s, tidy 0s, docs 600ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
