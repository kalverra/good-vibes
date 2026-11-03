# Phase 2: Final review

## Done

- Added `implement.final.reviewers` to the plain config, profiles, defaults, and final role resolution. Final reviewers
  inherit the final worker's harness, and an empty list means no final review.
- Broadened the gate so it runs when either `final.verify` or `final.reviewers` is non-empty. A gate with reviewers only
  skips verify and goes straight to the whole-change review.
- Added the `final-reviewer.md` template. Final reviewers get every phase handoff, the proposal, the design, the final
  verify output, the review context, and the diff since `Run.Base`. They judge the change as a whole and look for
  cross-phase problems.
- Added `prompts.final_reviewer` and `prompts.final_worker` overrides. The final reviewer override must render
  `.Context` when review context is set, matching the task and handoff templates.
- Final blockers set the gate stage to `fix`, go to the final worker with every handoff, and send the gate back through
  verify and review. Final nits go to `Run.Nits` with a `final review:` prefix.
- Saved final verdicts in `GateState.Verdicts` as reviewer, approval, blocker count, and nit count.
- Large diffs write the full diff to `.good-vibes/runs/<id>/final.diff` inside the run worktree. Prompts inline up to
  200 KB; above that they carry `git diff --stat` and the file path.
- A final reviewer that edits the worktree is reset and stops the run, like any other reviewer.
- Added the `Final gate` roster row to the start screen when the gate is on. It is the last row after the phases, edits
  worker and reviewers like a phase row, and never receives `A` copies. `tab` reaches it even when the screen has no
  phase plan, such as a one-phase design or a pre-roster resume.
- New runs seed the final row from the selected style/profile's resolved final lineup, and style changes reload it.
  Resumes use the saved `Run.Final`; edits are saved through `orchestrate.Options.Final` on both paths.
- Added `Selection.Final` and `PickOptions.Final` so the start screen can carry the final row to the run.
- `implement --print` and `status` print the final lineup and final verify commands. Resume printing and previews use
  the saved final lineup, with a config fallback for older runs.
- Updated `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`, regenerated `docs/llms.txt`, and fixed
  the phase review blockers around style changes and single-phase final row editing.

## Deviations

- Phase 1 kept the gate off unless `final.verify` was non-empty. This phase changes the gate condition to
  `final.verify || final.reviewers`, as the design says.
- The final gate row is stored as `Run.Final` and `Selection.Final`, not as an entry in the phase `Roster` slice. The
  roster type only describes phases; keeping the final lineup separate avoids saving a fake phase and keeps `A` from
  copying into it.
- The design did not name the final verdict file, so final reviews use `final-review-<n>.md` inside the worktree run
  folder and archive it to the project run folder like other verdicts.
- `--print` and `status` also print the final verify commands, not just the lineup, because the design's start-screen
  section asks for both. `land` is left to Phase 4.

## Open issues

- `final.land` is not implemented yet. That belongs to Phase 4, so `--print` and `status` do not print a landing choice.
- The run summary and the gate stage/summary lines in `status` are Phase 3. `GateState.Verdicts` is in place for the
  summary to read.
- A resume at the `review` stage has no saved successful verify output, so the final reviewer prompt says the final
  verify passed instead of repeating the output. Failed verify output is saved while the stage is `fix`.
- A resume still only records the fix usage from the current invocation in the `final` checkpoint. Earlier fix usage is
  not persisted in the gate state; this is the same caveat Phase 1 left.
- The full diff file lives inside the run worktree, so it goes away with the worktree after a real-commit run finishes.

## Files touched

- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gitx/worktree.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/prompts/final-worker.md`
- `internal/orchestrate/roles.go`
- `internal/orchestrate/roles_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/preview.go`
- `internal/tui/tui_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/cli/change_cmds.go`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `docs/llms.txt`

## Next-phase notes

- Phase 3 can read `Run.Gate.Verdicts`, `Run.Gate.Round`, `Run.Gate.Blockers`, and `Run.Nits` for the final gate
  summary.
- Add `summary.md` handling, the summary print after `implement`, and the gate stage/summary path in `status`.
- Phase 3 should include final review nits in the summary's open nits; they already carry the `final review:` prefix.
- Phase 4 adds `final.land`, so extend the final plan print and status output with the landing choice then.
- Keep the final roster row in the start screen's `Selection.Final` path when adding landing prompts.

## Run log

- Mode:
- Checkpoints: task-4, task-5, task-6, phase-2-review-2
- Verify: passed
- Rounds used: 2 of 2
- Nits:
  - phase 1 review: internal/orchestrate/run.go:833-838 — `beginFinalGate()` already calls `r.save()` when it creates
    the gate, so the `r.save()` immediately after it in `loop` is a redundant write of the same state. Drop it, or move
    the save out of `beginFinalGate` so each call site owns its persistence (one idiom for one job).
  - phase 1 review: internal/orchestrate/commit.go `taskPlans` — the phase commit message is built for every checkpoint
    and then discarded when `checkpoint.Final` is set. An if/else on `checkpoint.Final` (guard clause) would put the
    special case first and skip the wasted `Sprintf`.
  - phase 2 review: internal/cli/implement.go:319 (chooseStart) still seeds `PickOptions.Final` with `initial.Final` on
    new runs, but `initFinal`/`changeStyle` now ignore `opts.final` unless resuming, so the value is dead on the new-run
    path. Harmless (it equals `styles[style].Final`), but dropping it or a one-line comment on `PickOptions.Final`
    saying it is the resume seed would save the next reader a trace.
