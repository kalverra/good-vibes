# Task 2: Task and phase follow-up review rounds

## Done

- Every task and phase review round now records `Rounds`, the judged `Reviewed` tree, blocked `Findings`, and `Verdicts` on `Cursor.Review`; task approval, phase-review approval, and `beginPhase` clear it.
- `reviewFollowUpContext` builds a `<stem>-fix` packet from the prior reviewed tree, and `reviewerPrompt` receives the shared `reviewFollowUp` struct.
- `prompts/reviewer.md` renders `## Follow-up round` after `## Verify`, naming the prior verdict files and findings and asking the reviewer to confirm each fix against the fix-only diff.
- `docs/concepts/orchestrated-runs.md` documents task and phase follow-up rounds across resumes.
- New run tests cover task and phase round-2 prompts, fix-only packets, a cleared-reviewer-session resume that continues `Rounds`, and a clean round-1 reset on the next task.

## Deviations

- `recordReview` records the state on the cursor but does not save it itself. Saving there emitted an extra `state` event and broke the round-trace goldens; the round loop's existing save after a rejection or approval persists the same state.
- The reviewed-tree read costs two git processes per review, so `runGitBudget` moved from 66 to 70. The design requires `worktree.Tree()` for `Reviewed`.

## Open issues

- No late-round narrowing yet: every review finding is recorded as blocking, deferred findings do not reach `Cursor.FollowUps`, and `feedback.md` still lists every finding.
- Close-out and summary still read only final-gate follow-ups until Phase 2 and Phase 3 wire task and phase follow-ups through `Run.AllFollowUps()`.

## Next-phase notes

- Move the findings split into the task review callback and the phase review callback: call `Policy.splitReviewFindings(gateFindings(verdicts, nil), cur.Review.Rounds)` after the round is recorded, keep only blocking findings in `Review.Findings`, and append the rest to `Cursor.FollowUps`.
- Filter `reviewOutcome.verdicts` down to blocking issues before `fileFeedback`, and tick each phase reviewer whose remaining blocking issues are empty so `## Reviews` has no stale unticked box.
- Use the cumulative `Review.Rounds` for the cutoff; it already survives a resume while `Cursor.Round` resets.
- Keep `recordReview` free of an immediate save unless the golden traces are updated deliberately.

## Commit

feat(orchestrate): follow up task and phase reviews

A rejected task or phase review now keeps its judged tree, findings, and verdict files across rounds and resumes, so a fresh reviewer still confirms the prior findings against a fix-only diff instead of reviewing blind. Reusing the final gate's follow-up block keeps one review shape across all three scopes.
