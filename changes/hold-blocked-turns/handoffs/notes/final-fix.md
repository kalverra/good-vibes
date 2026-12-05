# Final gate fix

- Reworded the Herdr guide's hosted-turn paragraph: a request file now ends the turn and the lane holds as a
  `question` until the person answers in the pane, or stops once `implement.wait.timeout` passes.
- Added the live-hold case to the dashboard, `status <slug>`, and `watch` paragraphs in the command reference. Each says
  a live hold shows its heading and next step with no resume command, an expired hold reads as stopped, and links to
  [Run state](run-state.md#holding-in-place) instead of restating the heading table.
- `holdBlockedTurns` stops at the first expired hold instead of waiting out every blocked reviewer. The remaining
  blocked results stay in their slots for the existing settle and stop, so the batch spends one timeout and the saved
  `Pending`/`Blocker` keep naming the first reviewer. Added a two-reviewer test that pins the second `Unblocked` is
  never called, the batch stops inside one timeout, and the markers name reviewer 1.
- Folded the wait settings into `applyHoldConfig` beside `applyRetryConfig`, called from both `setup` and
  `setupResync`. `waitPreCheck` now reads the parsed `waitPoll` directly instead of applying a third default.
- `holdTurn` dispatches on the block each re-run leaves, so a cleared dialog whose resumed turn ends with a request
  file becomes a `question` hold under the first hold's start and deadline instead of dropping the question.
- `resolveHold` prefers the first live `blocked`, `question`, or `pre-check` hold in lane order and falls back to a
  live `retry` only when no lane needs a person, so an earlier retry cannot hide a later dialog or clear its blocker.
- Reworded the run-level hold in `runview`, the feed, and the run-state reference to say it is the first live blocked,
  question, or pre-check hold in lane order, or the first live retry when no lane needs a person.

## Commit

fix(orchestrate): hold every block on one deadline

A cleared dialog's resumed turn could ask a question that the hold loop saved as another dialog, and a reviewer batch
could wait out a second timeout after the first hold expired, risking a re-sent prompt on resume. The hold now
dispatches on each re-run's block and stops the batch at its first expired hold. The Herdr guide and command reference
now describe the live hold and its expired fallback the same way the views render them.
