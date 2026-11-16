# Phase 2: Phase 2: Orchestrator review checkbox lifecycle and docs

## Done

### Task 3: Seed, reset across fix rounds, tick per approved reviewer, and protect `## Reviews` checkboxes during `reviewPhase` and `finalGate` in `internal/orchestrate` (including prompt stripping and folding ticked `design.md` into the branch checkpoint), with orchestrator end-to-end tests.

- Added `syncReviewScope`, `resetReviewScope`, and `tickApprovedReviews` in `internal/orchestrate/lane.go`, and wired `reviewPhase` to seed `Phase <N> review:` checkboxes before review rounds, reset them before `phaseFixTurn`, and tick each approved reviewer using the configured role string.
- Wired `beginFinalGate`, `selectFinalRoles`, `finalGate`, `finalFixStep`, `finalReviewStep`, and `approveFinalGate` in `internal/orchestrate/run.go` and `internal/orchestrate/final.go` to seed, sync, reset across fix rounds, tick per approved reviewer, and fold ticked `design.md` into the branch checkpoint (both on fix checkpoints and first-round approvals via `foldSummary`).
- Updated `internal/orchestrate/group.go` (`tickPhase`) and `internal/orchestrate/integrate.go` so parallel phase landings carry `Phase <N> review:` checkboxes onto the run `design.md`.
- Added end-to-end orchestrator tests in `internal/orchestrate/review_checkbox_test.go` covering phase cadence, final gate, max-rounds stops, checkpoint folding, prompt `## Reviews` stripping, and worker/reviewer tick protection via `afterTurn` and `checkReviewTree`.

### Task 4: Expose review counts in `good-vibes status` / `runview` when `## Reviews` is present and update `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, and `docs/reference/commands.md`.

- Added `ReviewsDone` and `ReviewsTotal` to `runview.View` in `internal/runview/runview.go`, populated from `design.Reviews()` when `## Reviews` is present.
- Updated `good-vibes status` in `internal/cli/change_cmds.go` to append `(reviews D/T)` or `(gate: unapproved)` in the summary table when reviews are open, and print `reviews: D/T passed` in `status <slug>` when `## Reviews` has items.
- Added unit tests `TestLoadReviewsCounts` in `internal/runview/runview_test.go` and `TestStatusShowsReviewCounts` in `internal/cli/cli_test.go`.
- Updated `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, and `docs/reference/commands.md` to document `## Reviews` checkboxes, lifecycle/gate enforcement, and `status` output.

## Deviations

### Task 3

- Matched approved reviewers by their configured role index (`l.lineup().Reviewers[i].String()` / `r.run.Final.Roles()[i].String()`) rather than only `Verdict.Reviewer`, because a reviewer's verdict front matter may omit the model or tier (e.g. `reviewer: fake`).

## Open issues

None.

## Next-phase notes

### Task 3

- `change.TrimDesign` already strips both `## TODO` and `## Reviews`, so all worker and reviewer `## Design` prompt sections exclude `## Reviews` (while diff-carrying review prompts still show `design.md` diffs).
- `approveFinalGate` now calls `foldSummary` when no `final` fix checkpoint was created, ensuring first-round final-gate approvals commit the ticked `## Reviews` checkboxes onto the branch checkpoint immediately.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/review_checkbox_test.go`
- `internal/orchestrate/run.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint reused, test 38.3s, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
