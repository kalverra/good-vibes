# Phase 1 handoff: Review cadence setting and phase review

## Done

- Added `implement.review_cadence` to `ImplementConfig` and `ProfileConfig`, with `phase` as the default and validation
  for `phase` or `task` on the base key and every profile.
- Lowered `max_rounds` from `3` to `2` in `defaults.toml`.
- Saved `review_cadence` in `Run.Settings`, so a resume keeps the cadence a run started with. Saved runs without the key
  keep the current config value.
- Generalized `review()` to take a diff base and review scope instead of reading the last checkpoint itself. Added
  `.Scope` (`task` or `phase`) to the reviewer prompt data and embedded reviewer template.
- Added phase review under `phase` cadence:
  - Tasks still run worker, verify, approval, and checkpoint, but skip the per-task reviewer turn.
  - `endPhase()` runs `reviewPhase()` over the whole phase diff before the handoff.
  - A phase blocker starts a fix round with the findings and phase task list; the fix runs verify, writes a checkpoint,
    and is reviewed again against the same phase diff base.
  - Rounds count against `max_rounds`, and `Run.PhaseReview` saves the pending fix so a resume starts at the fix turn
    instead of repeating an approved task.
  - Phase cadence keeps one reviewer conversation per phase, regardless of `reviewer_session`.
- Updated `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and the affected command wording for review
  cadence, the new default, phase fix rounds, and `.Scope`.
- Added loop tests for task cadence, phase cadence, a phase blocker fix round, and a max-round stop that resumes at the
  phase fix turn.

## Deviations

- Phase fix turns use a dedicated `renderPhaseFix` prompt rather than `renderWorker`. It carries the findings, phase
  task list, verify commands, design path, and worker rules, which kept the task prompt from implying a single task was
  in progress.
- `endPhase()` now re-reads `design.md` after phase review and no longer takes a design argument. This avoids using a
  design snapshot from before a phase fix worker turn.
- Phase review task text uses `Phase.Name` directly. In this repo phase names already include the `Phase N:` prefix, so
  prepending it would duplicate the heading.
- Phase fix checkpoints use the name `phase-<n>-review-<round>` and message `Fix phase <n> review findings: <phase>`,
  since the design did not name them.
- Config validation moved the per-profile checks into `validateProfiles()` to keep `Validate` under the lint complexity
  limit after adding the cadence switch.
- Existing orchestrate loop tests now set `review_cadence = "task"` in the shared fixture to preserve their original
  task-review intent. New tests set `phase` explicitly.

## Open issues

- Phase 2's trivial-diff skip is not implemented. Phase reviews still send docs-only and test-only phase diffs to
  reviewers.
- Phase 3's verify log naming is not implemented. `runVerify()` still writes `verify-r<round>.log`, so task and phase
  fix verifies in the same round can overwrite one another. The targeted-test rule is already present in `renderWorker`;
  the phase fix prompt also carries it.
- Phase 4 has not started. The TODO parser still requires a `Docs:` task, and the design skill still describes
  horizontal task splits.
- A run stopped before this change has no saved `review_cadence`, so its resume uses the current config default:
  `phase`.
- A phase review resumed after a non-blocker stop re-runs with an empty verify output unless a fix turn runs first. Run
  state records the verify pass/fail but not the output.
- Phase fix checkpoints participate in per-task commit grouping and show up as an extra task-like line in commit
  messages.

## Files touched

- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/reviewer.md`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/roles_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/state.go`
- `internal/cli/implement_test.go`
- `internal/watch/watch_test.go`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `docs/reference/commands.md`
- `docs/llms.txt`

## Next-phase notes

- Phase 2 should apply the skip in both task review and phase review. In phase cadence it must skip the phase review
  without starting a fix round, and it should still emit a visible review event for the dashboard.
- Phase 3 should replace the shared `verify-r<round>.log` path with task and phase-fix names. `runVerify()` currently
  has one call site in `task()` and one in `phaseFixTurn()`.
- Keep `renderPhaseFix` rules aligned with `renderWorker` as Phase 3 changes worker guidance.
- Phase 4 changes to the TODO parser and design skill will invalidate the `Docs: none` tasks used by the current loop
  tests; update those fixtures when the parser starts allowing phases without a docs task.

## Run log

- Mode: balanced
- Checkpoints: task-1, task-2, task-3, task-4
- Verify: passed
- Rounds used: 1 of 3
