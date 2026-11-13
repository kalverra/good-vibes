# Task 4 notes

## Done

- Run scope now detects when saved phases do not share one worker or reviewer list and marks the **All phases** row and
  role cards **mixed across phases**. It snapshots the first available phase for editing, warns before an edit, and an
  editor opened from a mixed card says the confirmation applies the run lineup to every phase.
- Constructing the form, moving between scopes, receiving discovery, canceling, and submitting unchanged leave the mixed
  roster alone. A style change deliberately rebuilds a fresh prefilled roster and run snapshot. A confirmed run-wide
  edit replaces workers and reviewers on every phase, preserves cadence, clears profile markers, and replans the new
  run's inherited final gate.
- A resumed run now replans an inherited final gate after a confirmed run-wide edit: the worker follows the last
  applicable phase and the reviewers follow the run. Explicit final workers or reviewer lists stay independent. The
  returned resume plan keeps its run id, current-phase roles, roster, final lineup, final verify, and teams.
- Added integration-level picker tests for mixed run display and preservation, mixed edits, editor cancellation,
  duplicate-reviewer validation, resume unchanged submission, resume final replanning, explicit final survival,
  current-phase roles when phase 2 is next, discovery refresh with an open editor, style changes, cancellation, and
  single-phase/boundary forms.

## Deviations

None.

## Open issues

- A resumed plan has no flag that says whether the final worker was inherited or explicitly configured. The form infers
  inheritance by comparing the saved final worker with the last applicable phase's worker, while reviewers use
  `FinalLineup.ReviewersFrom`. A configured final worker that exactly equals the last phase worker would be treated as
  inherited.
- Phase-scope `A` on a resumed run still uses plain `recomputeFinal`, so it leaves a saved inherited final untouched.
  The design scopes final replanning to a confirmed run-wide edit, and `A` keeps its existing phase behavior.

## Next-phase notes

- Keep `runRoles` as the snapshot and `runWorkerMixed`/`runReviewersMixed` as display state. They must never write the
  roster; only `applyRunEdit` writes after a confirmation.
- `applyRunEdit` now calls `recomputeFinalAfterRunEdit`, which is the seam that distinguishes a resume's inherited final
  from an explicit one. New runs still plan from the style.
- `finalWorkerFromRun` is cleared when a person edits the final worker and recomputed when a style or resume final is
  adopted. Do not persist it or expose it through `PickOptions`.
- The mixed test helpers (`mixedRoster`, `mixedRunScopeForm`, `resumedMixedForm`, `resumedMixedFormAt`) cover by-effort
  and resume shapes and are ready for the docs task to reference from the picker behavior.
- Docs remain for the third Phase 2 task: run-wide selection is the default, individual phases and the final gate are
  exceptions, and mixed saved rosters are labeled rather than unified.
