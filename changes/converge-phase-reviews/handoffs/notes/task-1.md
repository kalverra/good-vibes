# Task 1: Persist per-scope review state

## Done

- Added `ReviewState` (`Rounds`, `Reviewed`, `Findings`, `Verdicts`) and `Cursor.Review` plus `Cursor.FollowUps` in `internal/orchestrate/state.go`, with a clone method for saved lane snapshots.
- Cleared `Cursor.Review` on task approval, on phase-review approval, and in `beginPhase`; `Cursor.FollowUps` stays for the whole lane.
- Cloned `Review` and `FollowUps` in `cloneLaneState`, so a group lane snapshot never shares those slices with the live lane.
- Generalized `finalFollowUp` into `reviewFollowUp` and added a `FollowUp` field to `reviewerPrompt`; the final gate's behavior is unchanged.
- Added state round-trip, resume/ClearHerdrSessions, group-clone, `beginPhase`, and task-approval reset tests.

## Deviations

None.

## Open issues

- Nothing records `Cursor.Review` during a run yet: `lane.review` still returns only verdicts, and `reviewer.md` does not render `.FollowUp`. Until the next task wires those, a resume has no review history to preserve.

## Next-phase notes

- Record `Rounds`, `Reviewed` (`worktree.Tree()`), `Findings`, and `Verdicts` (verdict file paths) after each task and phase review, then use cumulative `Review.Rounds` rather than `Cursor.Round` across resumes.
- Add the `reviewFollowUpContext` helper in `lane.go` and render `## Follow-up round` in `prompts/reviewer.md` after `## Verify`, so the stable sections keep the cached prefix.
- The `reviewFollowUp` type and the `reviewerPrompt.FollowUp` field are already in place; only the context builder and template section remain.

## Commit

feat(orchestrate): save task and phase review history

Task and phase reviews need to remember what the last round found so a fresh reviewer session can confirm fixes after a resume. Saving the reviewed tree, findings, verdict paths, and deferred follow-ups on the lane cursor gives later rounds and the close-out one place to read them.
