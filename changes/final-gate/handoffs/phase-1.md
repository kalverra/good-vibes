# Phase 1: Final verify and fix rounds

## Done

- Added `[implement.final]` with `verify`, `worker`, and `max_rounds` to `ImplementConfig` and `ProfileConfig`, with
  embedded defaults and validation. Profiles overlay the keys individually.
- Added `ResolveFinalRoles` and `FinalRoles`. A run resolves its final worker from the last phase's lineup, or from
  `final.worker` when set, and saves it in `Run.Final`. The final verify commands are saved in `RunSettings.FinalVerify`
  so a resume keeps them when config changes.
- Routed all three former `finish()` call sites through `runner.complete(ctx)`. The run now runs the final gate, then
  closes.
- Added the final gate:
  - Runs `final.verify` on the whole run worktree with `verify-final-r<n>.log`.
  - Sends a failure to the final worker through the new `prompts/final-worker.md`, with the failed output, every phase
    handoff, and the proposal and design on the first turn.
  - Runs verify again after each fix. Fix turns are bounded by `final.max_rounds`, falling back to
    `implement.max_rounds` when it is zero.
  - Stops with `max rounds (N) reached in the final gate` when the budget runs out.
  - Writes a `final` checkpoint under the last phase, task `0`, when a fix round ran and verify passed.
- Added `Run.Gate *GateState` with `stage`, `round`, `verify`, and `blockers`. The gate start is saved right after the
  last handoff, including when the last phase is a parallel group. Resume starts at the saved stage with a fresh fix
  budget and does not repeat the last handoff or any phase.
- Added final checkpoint commit handling: `--per task` and `--per phase` write `Final gate fixes for <slug>` as its own
  commit, and `--per squash` folds it into the single commit.
- `commit` now warns `final gate has not approved this run` when a stopped run's gate is not approved.
- Updated `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` for final verify, the final worker, and
  gate resume.

## Deviations

- The design's `[implement.final]` block also lists `reviewers` and `land`. This phase adds only the three keys the
  phase names; the later phases add the rest.
- The gate starts through `beginFinalGate`, called from the sequential loop, group landing, and `complete`, instead of
  one set point. This saves the gate immediately after the last handoff and still covers a resumed run whose saved phase
  is already gone.
- `complete` does not call `writeSummary` yet; that belongs to Phase 3.
- `GateStageReview` currently approves directly because final reviewers do not exist until Phase 2.

## Open issues

- The gate turns on only when `final.verify` is non-empty. Phase 2 must broaden the condition to include
  `final.reviewers`.
- `GateState` has no `Verdicts` field yet. Phase 2 adds it with `final.reviewers`.
- If a run stops after a fix turn but before the gate approves, the resumed invocation only records the fix usage from
  that invocation in the `final` checkpoint. Earlier fix usage is not persisted in the gate state.
- Final reviewers, the final roster row, the run summary, and landing are still to come in later phases.

## Files touched

- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/final.go`
- `internal/orchestrate/prompts/final-worker.md`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/roles.go`
- `internal/orchestrate/roles_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/commit.go`
- `internal/orchestrate/commit_test.go`
- `internal/cli/commit.go`
- `internal/cli/commit_test.go`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`

## Next-phase notes

- Add `final.reviewers` to `FinalConfig`, `ProfileConfig`, `FinalRoles`, `FinalLineup`, and `ResolveFinalRoles`.
- Update `beginFinalGate` so the gate is on when either final verify or final reviewers are configured.
- Implement the review stage in `finalGate`: use `GateStageReview`, the final reviewer template and override, the full
  diff since `Run.Base`, `Gate.Verdicts`, `Gate.Blockers`, and `Run.Nits`.
- Use `Run.Final` as the source for the final reviewer lineup so a resume keeps the same agents.
- Extend the final worker prompt with review blockers. The prompt already accepts the verify failure path.
- Add the final roster row, `--print`/`status` output, and the saved-lineup resume behavior in the second Phase 2 task.
- Update both docs again for final review and the roster row; the new final gate sections are the places to extend.

## Run log

- Mode:
- Checkpoints: task-1, task-2, task-3
- Verify: passed
- Rounds used: 1 of 2
- Nits:
  - phase 1 review: internal/orchestrate/run.go:833-838 — `beginFinalGate()` already calls `r.save()` when it creates
    the gate, so the `r.save()` immediately after it in `loop` is a redundant write of the same state. Drop it, or move
    the save out of `beginFinalGate` so each call site owns its persistence (one idiom for one job).
  - phase 1 review: internal/orchestrate/commit.go `taskPlans` — the phase commit message is built for every checkpoint
    and then discarded when `checkpoint.Final` is set. An if/else on `checkpoint.Final` (guard clause) would put the
    special case first and skip the wasted `Sprintf`.
