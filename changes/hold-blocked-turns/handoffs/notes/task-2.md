# Task 2 note

## Done

- `takeTurns` now lets the whole reviewer batch finish, then holds each blocked reviewer that can wait in place, in index order, and folds the settled result back into its slot before settling markers and running `resetNothing`.
- A held reviewer settles through `ResumePending`, clears `Pending`, `Blocker`, and `Hold`, and keeps its own verdict and session. A hold that times out stops the batch with today's blocked markers.
- A hold ends as a halt when a sibling lane stops the run, and a holding lane leaves sibling lanes free to keep running.
- Updated the parallel-group paragraph in `docs/concepts/orchestrated-runs.md`.
- Added tests for a held reviewer, several holds in index order, an expired batch hold, and a sibling halt beside a holding lane.

## Deviations

None.

## Open issues

- `canHold` still refuses a hosted request file, so a reviewer or worker that asks a question still stops. Phase 2 replaces that with the `question` hold.

## Next-phase notes

- Every batch hold already goes through `holdBlocked`, so Phase 2 should extend that loop for `Answered` rather than add a second batch path.
- Batch reviewers are held one at a time in index order, so the single cursor `Blocker`/`Hold` slot is never shared by two live holds. Keep that rule when adding question holds.
- `TestHoldEndsWhenRunHalts` shows how to build a sibling lane with a `groupProgress` store over a shared worktree; reuse it for further lane-coordination tests.

## Commit

feat(orchestrate): hold blocked reviewer batches

A reviewer batch used to stop the run on its first blocked turn, even when the agent could be answered in its pane. Holding each blocked reviewer after the batch finishes lets the other verdicts land and the run continue, while a sibling's stop still ends the wait as a normal halt.
