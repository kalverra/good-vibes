# Phase 2 handoff: Roles, style, and run state without modes

## Done

- Replaced `internal/orchestrate/mode.go` with `roles.go`: `ResolveRoles` reads the worker, reviewers, and round limit
  from `[implement]`. Deleted `Mode`, `Presets`, `ModeNames`, `AllModeNames`, `ResolveMode`, and the transitional
  `ModeConfig`, `ImplementConfig.Mode`, `WorkerHarness`, and `Modes` fields.
- Dropped the mode argument from `Roles.Validate`; messages name `implement.worker`, `implement.reviewers`, and
  `implement.max_rounds` instead.
- Reworked `internal/cli/implement.go`: added `--style`, `--profile`, and `--max-rounds`; removed `--mode`. Agent flags
  and `--harness` are flag-layer values now, and the CLI `resolveRoles` helper is gone.
- Built start choices from the single session, the current config, and each profile. A profile choice reloads config
  with that profile before running, so its lineup and run settings both apply.
- Added list-valued flag support in config (TOML arrays in `parseScalar`) so repeated `--reviewer` values reach
  `implement.reviewers` as a flag layer.
- Added `tui.StyleOrchestrated`, `Profile` to `StyleChoice`, `Selection`, and `PickOptions`, and selected start-screen
  entries by style plus profile. The dashboard HUD shows the profile when set.
- Renamed `Run.Mode` to `Run.Profile` and added `RunSettings` (`reviewer_session`, `review_context`, `prompts`). New
  runs save settings at start; resume applies them over the loaded config and reuses saved roles.
- Removed `Mode` from the worker, reviewer, handoff, and handoff-review prompt structs and from both embedded templates.
- Updated CLI, TUI, orchestrate, and watch tests from old mode names to profiles and `tui.StyleOrchestrated`.
- Updated `README.md`, `docs/concepts/orchestrated-runs.md`, and `docs/concepts/implement-sessions.md` for styles and
  profiles. Also refreshed directly invalidated docs and templates: `docs/reference/commands.md`,
  `docs/guides/herdr.md`, `docs/reference/config.md`, the generated implement skill, and `docs/llms.txt`.

## Deviations

- Handoff review now depends only on `implement.reviewer_session`. With `"task"`, no phase-boundary review runs; with
  `"phase"`, reviewers check the handoff. The old rule also special-cased `simple` and `balanced` by mode name. With
  modes gone there is no profile-name replacement, so a task-scoped profile with several reviewers now skips the handoff
  review where the old `intense` and `extreme` modes ran one.
- Several Mode-named plumbing fields remain: `Options.Mode`, `Event.Mode`, `RoleRequest.Mode`, `DashboardOptions.Mode`
  (deprecated fallback), `watch.Snapshot.Mode`, `formOptions.mode`, and the run log's `- Mode:` line. They all carry
  profile labels now. The design only renamed `Run.Mode` and removed prompt `Mode`, so these were left alone to keep the
  change scoped.
- `Run.Settings` is a value field. A run from before this change has an empty `reviewer_session`, which marks it as
  settingless and makes resume use the current config. Old state files that still have a `"mode"` key lose that label
  because `Run.Profile` uses `"profile"`.
- Resume prefers saved `Run.Roles` and only resolves config roles as a fallback. This keeps an edited or missing profile
  from changing a stopped run's lineup; the design required saved settings but did not spell out the roles fallback.
- A selected profile entry reloads the whole config with that profile, not just its lineup, so profile `prompts`,
  `review_context`, and `reviewer_session` reach the loop.
- `--run` rejects `--style` and `--profile`, and resume rejects agent flags and `--max-rounds`. The design did not
  specify this, but it keeps resume on saved settings instead of silently ignoring new-run flags.
- Extra docs and the generated implement skill template were updated beyond the three named docs because they documented
  the removed `--mode` flag.

## Open issues

- The design has no phase after Phase 2. The change is ready for close review, not another implementation phase.
- Decide whether to finish removing the remaining Mode-named plumbing fields before close or record them as follow-ups.
  Watch still prints the profile under a `mode` label even though the value is now `Run.Profile`.
- `config.Validate` accepts `max_rounds = 0`, but `ResolveRoles` and `Roles.Validate` require at least 1. Such a config
  loads and then fails when a run resolves roles. This comes from Phase 1 and remains unfixed.
- Custom reviewer templates that still use `{{.Mode}}` fail to render. This is expected; the prompt and config docs say
  so.
- Historical ADR summaries in `docs/decisions/` and `docs/llms.txt` still describe modes. They are history, not current
  behavior, and were left unchanged.

## Files touched

- `internal/orchestrate/mode.go` (deleted)
- `internal/orchestrate/roles.go`
- `internal/orchestrate/roles_test.go`
- `internal/orchestrate/roster.go`
- `internal/orchestrate/roster_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/prompts/reviewer.md`
- `internal/orchestrate/prompts/handoff-reviewer.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/cli/cli.go`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/commit.go`
- `internal/cli/commit_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/watch.go`
- `internal/tui/preview.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/catalog.go`
- `internal/tui/tui_test.go`
- `internal/watch/watch.go`
- `internal/watch/watch_test.go`
- `internal/watch/render_test.go`
- `README.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/concepts/implement-sessions.md`
- `docs/guides/herdr.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/testdata/golden/skills/implement/SKILL.md`
- `changes/implement-profiles/handoffs/phase-2.md`

## Next-phase notes

- No Phase 3 exists in the design. The next step is the close skill and a person's review, then
  `good-vibes done implement-profiles`.
- Before closing, decide whether the leftover Mode-named fields and the `max_rounds = 0` validation mismatch are
  follow-ups or small last cleanups.
- Re-run `go test ./... && golangci-lint run ./... && good-vibes docs lint` before close; all three passed at the end of
  this phase.

## Run log

- Mode: balanced
- Checkpoints: task-5, task-6, task-7, task-8, task-9, task-10, task-11
- Verify: passed
- Rounds used: 1 of 3
