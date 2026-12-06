# Task 6 note

## Done

- Added `SuggestFinalWorker`: a `high` pair rating with `implement.final.worker` unset suggests the first phase's first reviewer as the final worker, with the reason `high-rated change`.
- Saved the suggestion source and reason on `FinalLineup`, so the start screen's final row, `--print`, and `status` show `suggested · high-rated change`.
- Kept config, a risk `final.worker` overlay, and a person's final-worker edit ahead of the suggestion; a phase edit no longer cancels it, while a run-wide reviewer edit moves it with the first phase reviewer.
- `good-vibes design <slug>` now prints the suggested review cadence per phase once the TODO grammar validates.
- Added the planner line to the `gv-design` skill template and documented the final-worker suggestion in the concept and config reference.

## Deviations

- The design named no fields for carrying the suggestion. `FinalLineup` gained `WorkerSource` and `WorkerReason`, following the cadence source pattern.
- The design command prints the plan immediately after TODO validation, before the unfilled-section refusal, because TODO ratings and phase splits are what the planner is tuning.

## Open issues

- The full-run fallback (`resolveFinalLineup`) can only apply the suggestion when the run saved a pair with a rating. A plain orchestrated run always gets its final lineup from the start plan, so this fallback is not the normal path.
- A plain orchestrated choice still does not apply `implement.risk.<level>.final` overlays, so a risk `final.worker` winning is covered on the pair path; the plain path keeps its pre-existing behavior.
- A person who edits the final worker back to the exact suggested role keeps the `suggested` source, because the value matches the suggestion.

## Next-phase notes

- Task 6 is the last task in the design's TODO.
- `SuggestFinalWorker` and `FinalWorkerNote` are the only new public seams; `applyFinalWorkerSuggestion` is the single place a `FinalLineup` receives the suggestion.

## Commit

feat(implement): suggest the final gate worker

A high-rated change now builds its final gate with a reviewer-grade model when final.worker is unset. The design command prints the suggested review plan so planners can tune ratings before implementation.
