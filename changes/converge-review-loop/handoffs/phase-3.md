# Phase 3: Phase 3: Suggest review cadence and the final worker

## Done

### Task 5: Add `SuggestCadence` with `[implement.suggest]` defaults (cadence per risk, a one-step raise for high complexity, `defer_limit`), apply it below person edits, risk entries, and an explicit `review_cadence`, and save `CadenceSource` and `CadenceReason` on each `PhaseLineup`. Show `suggested · <reason>` on the start screen, in `--print`, `status`, and the feed. Cover the rule cases, precedence, a resume that keeps the saved source, and the `hold-blocked-turns` ratings yielding `task, task, phase, phase`. Add **Suggested cadence** to `GLOSSARY.md` and update "Review cadence" in `docs/concepts/orchestrated-runs.md`.

- Added `implement.suggest` with per-risk cadence defaults, a high-complexity one-step raise, and `defer_limit`, plus validation and generated config docs.
- Implemented `SuggestCadence` and applied it below a person's edit, risk entries, and an explicit `review_cadence`, saving `CadenceSource` and `CadenceReason` on every `PhaseLineup`.
- Showed `suggested · <reason>` on the start screen, in `--print`, in `status`, and carried `cadence_source` and `cadence_reason` in the feed.
- Kept the saved source through run-time roster writes, so an agent edit after a resume does not lose it.
- Covered the rule cases, precedence, a resume that keeps the saved source, and the `hold-blocked-turns` ratings yielding `task, task, phase, phase`.
- Added **Suggested cadence** to `GLOSSARY.md` and updated **Review cadence** in `docs/concepts/orchestrated-runs.md`.

### Task 6: Suggest the final worker from the change's pair rating when `implement.final.worker` is unset, shown on the final gate row with its reason. Have `good-vibes design <slug>` print the suggested review plan after the TODO validates, and add one line to the `gv-design` skill template asking the planner to read it before settling phases.

- Added `SuggestFinalWorker`: a `high` pair rating with `implement.final.worker` unset suggests the first phase's first reviewer as the final worker, with the reason `high-rated change`.
- Saved the suggestion source and reason on `FinalLineup`, so the start screen's final row, `--print`, and `status` show `suggested · high-rated change`.
- Kept config, a risk `final.worker` overlay, and a person's final-worker edit ahead of the suggestion; a phase edit no longer cancels it, while a run-wide reviewer edit moves it with the first phase reviewer.
- `good-vibes design <slug>` now prints the suggested review cadence per phase once the TODO grammar validates.
- Added the planner line to the `gv-design` skill template and documented the final-worker suggestion in the concept and config reference.

## Deviations

### Task 5

- The design signature named `[]implement.PhaseBrief`, which does not exist. `SuggestCadence` takes `[]change.Phase`, and I corrected that line in the design.
- `defer_limit = 0` means no cap, matching the config comment. Only rated phases move; unrated phases stay at `change`, so a project with no ratings is not pushed into phase reviews.
- Config origins now flow through `StartInput` and `StartRequest`. When origins are nil, a non-empty `review_cadence` is treated as explicit; the loaded embedded default still loses to the suggestion.
- The start screen appends the suggestion to the phase's pill line rather than adding another row.

### Task 6

- The design named no fields for carrying the suggestion. `FinalLineup` gained `WorkerSource` and `WorkerReason`, following the cadence source pattern.
- The design command prints the plan immediately after TODO validation, before the unfilled-section refusal, because TODO ratings and phase splits are what the planner is tuning.

## Open issues

### Task 5

- A suggestion that moves every phase to `task` or `phase` leaves no change-cadence phase, so a final gate with no explicit reviewers or verify turns off. `TestPrepareStart/max_rounds_flag_beats_complexity` now reflects that.
- `status` and the feed show the saved source; they never recompute a suggestion after config changes.

### Task 6

- The full-run fallback (`resolveFinalLineup`) can only apply the suggestion when the run saved a pair with a rating. A plain orchestrated run always gets its final lineup from the start plan, so this fallback is not the normal path.
- A plain orchestrated choice still does not apply `implement.risk.<level>.final` overlays, so a risk `final.worker` winning is covered on the pair path; the plain path keeps its pre-existing behavior.
- A person who edits the final worker back to the exact suggested role keeps the `suggested` source, because the value matches the suggestion.

## Next-phase notes

### Task 5

- `cadencePlanFor` and `applyCadenceChoice` in `startplan.go` are the single resolution point; `Draft.initRoster` and `StartChoice.FillRoster` both use them.
- The final worker suggestion and printing the review plan from `good-vibes design` are still the second task in this phase.
- The reason text names the ratings first and appends `N phases would defer to the final gate` only to phases the defer rule moved.

### Task 6

- Task 6 is the last task in the design's TODO.
- `SuggestFinalWorker` and `FinalWorkerNote` are the only new public seams; `applyFinalWorkerSuggestion` is the single place a `FinalLineup` receives the suggestion.

## Files touched

- `.agents/skills/gv-design/SKILL.md`
- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/cli/reference.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/orchestrate/draft.go`
- `internal/orchestrate/draft_test.go`
- `internal/orchestrate/prepare_test.go`
- `internal/orchestrate/roster.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/suggest.go`
- `internal/orchestrate/suggest_cadence_test.go`
- `internal/orchestrate/suggest_final_worker_test.go`
- `internal/runview/runview.go`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/tui/form.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix 300ms, lint reused, markdown reused, changed: docs/reference/config.md, docs/reference/run-state.md, test 1m19.5s, test-runs 2m8.8s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
