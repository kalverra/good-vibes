## Done

- Routed integration reviews out of the task and phase follow-up lifecycle. `lane.review` now takes an explicit
  `reviewHistory` value: task and phase reviews pass `reviewHistoryOn`, and integration reviews pass
  `reviewHistoryOff`, so they neither build a follow-up context from `Cursor.Review` nor record one after the round.
- Added `TestRunIntegrationReviewKeepsNoFollowUpHistory`, a parallel-group run whose combined verify fails once and
  whose integration reviewer rejects once. It asserts the second integration prompt carries no `## Follow-up round` or
  prior finding, and that the finished run leaves `Cursor.Review` nil.
- Documented the choice in `docs/concepts/orchestrated-runs.md`: integration reviews reuse the task prompt but keep no
  review history, so every round starts fresh and an approved integration leaves nothing for the next scope.

## Deviations

- Chose the smaller of the two reviewer options: keep integration outside the mechanism rather than bring it in with
  `splitReviewOutcome`. The integration `approve` callback is left unchanged, so a stale review from a saved pre-fix
  state is cleared by the next `beginPhase` exactly as before.

## Open issues

- Integration reviews still share one verdict path across rounds because their stem uses the run cursor's attempt, not
  the group's. This predates the change and does not affect the follow-up decision.

## Next-phase notes

None. This is the final fix for the change.

## Commit

fix(orchestrate): start integration reviews fresh

Integration reviews share the task reviewer path, so they were saving follow-up state on the run cursor and later rounds silently followed up their own findings. They now run outside that lifecycle and leave no saved review for the next scope.
