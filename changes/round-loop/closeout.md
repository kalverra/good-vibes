# Close-out

## Consequences

- **What got easier:** Changing round limits, budget rules, stop conditions, or the verify step now edits one loop (`runRounds`) instead of four copies across tasks, phase reviews, integration, and the final gate. Round and budget rules have direct table-driven unit tests that run without starting a full run. Removing `budget`, `failsLimit`, and `verifyName` from `lane` eliminates cross-caller mutable override state; `runRounds` scopes `l.active` with `defer`, and `runVerify` takes an explicit `logName`.
- **What got harder:** Callers with minor differences in save timing or feedback labels must express them through `roundSpec`, `stageStore`, and `feedbackSink` options (`begin`, `passed`, `persist`, and label overrides) rather than inline control flow. Because `runRounds` checks budgets on entry as well as before each work pass, every caller must enter with fresh or resume-reset counters.
- **What we would revisit:** If more callers need distinct labels for budget stops versus feedback events, or extra saves inside a step, split budget-stop labels from feedback labels in `roundSpec` and standardize stage persistence across all loops.

## Alternatives considered

- **A shared helper per step** (`checkBudgets`, `recordGateFailure`, etc.): Rejected because the drift between the four loops was in step ordering and which budget each failure spent; per-step helpers would leave four copies of the control flow.
- **One loop function with caller flags:** Rejected because it would keep all four shapes and override fields inside one function under new names.
- **Moving `GateState` onto `Cursor`:** Rejected because changing `state.json` and the resume path was out of scope.

## Implementation notes

- **Verify-to-review persistence:** The design expected `localStage` not to persist stage transitions. Implementing phase review showed it must save `Cursor.PhaseReview = false` on the verify-to-review transition to preserve `"state"` events and resume behavior, so `localStage` gained a `persist` flag and `stageStore.set` returns whether a persisted transition occurred.
- **`PhaseReview` on approval:** The design proposed `PhaseReview = stage != stageReview`. Setting it only for `stageWork` and `stageVerify` instead keeps `PhaseReview` false when transitioning to `stageApproved`.
- **Divergent feedback labels:** `fileFeedback` gained an optional `label` override because phase review and integration use different labels for feedback files and `EventFeedback` than for `gateBudgetStop`.
- **Final gate fix save:** The final gate's `work` step calls `save()` after a successful fix turn to match pre-refactor `"state"` events.
- **Golden constraint:** The four-scenario round trace golden pins event numbers, log names, and saved fields; intentional changes to trace ordering or save timing will require updating those goldens.

## Follow-ups

- Unify reviewer fan-out across the four reviewer callers into one module.
- Unify the four checkpoint writers behind one checkpoint contract.
