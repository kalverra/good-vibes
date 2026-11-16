# Task 3

## Done

- Added `syncReviewScope`, `resetReviewScope`, and `tickApprovedReviews` in `internal/orchestrate/lane.go`, and wired `reviewPhase` to seed `Phase <N> review:` checkboxes before review rounds, reset them before `phaseFixTurn`, and tick each approved reviewer using the configured role string.
- Wired `beginFinalGate`, `selectFinalRoles`, `finalGate`, `finalFixStep`, `finalReviewStep`, and `approveFinalGate` in `internal/orchestrate/run.go` and `internal/orchestrate/final.go` to seed, sync, reset across fix rounds, tick per approved reviewer, and fold ticked `design.md` into the branch checkpoint (both on fix checkpoints and first-round approvals via `foldSummary`).
- Updated `internal/orchestrate/group.go` (`tickPhase`) and `internal/orchestrate/integrate.go` so parallel phase landings carry `Phase <N> review:` checkboxes onto the run `design.md`.
- Added end-to-end orchestrator tests in `internal/orchestrate/review_checkbox_test.go` covering phase cadence, final gate, max-rounds stops, checkpoint folding, prompt `## Reviews` stripping, and worker/reviewer tick protection via `afterTurn` and `checkReviewTree`.

## Deviations

- Matched approved reviewers by their configured role index (`l.lineup().Reviewers[i].String()` / `r.run.Final.Roles()[i].String()`) rather than only `Verdict.Reviewer`, because a reviewer's verdict front matter may omit the model or tier (e.g. `reviewer: fake`).

## Open issues

None.

## Next-phase notes

- `change.TrimDesign` already strips both `## TODO` and `## Reviews`, so all worker and reviewer `## Design` prompt sections exclude `## Reviews` (while diff-carrying review prompts still show `design.md` diffs).
- `approveFinalGate` now calls `foldSummary` when no `final` fix checkpoint was created, ensuring first-round final-gate approvals commit the ticked `## Reviews` checkboxes onto the branch checkpoint immediately.
