# Phase 1 handoff: Run settings and profiles in config

## Done

- Added plain run settings under `[implement]`: `style`, `profile`, `worker`, `reviewers`, and `max_rounds`.
- Added embedded defaults: `style = "session"`, an empty profile, a `mid` worker, one `top` reviewer, and three rounds.
- Added `ProfileConfig` and `implement.profiles.<name>.*` with the run settings a profile may override.
- Removed `implement.mode`, `implement.modes`, and `implement.worker_harness` from the config schema and defaults. A
  file that still sets one fails as an unknown setting.
- Validated `implement.style`, `implement.max_rounds`, and profile `max_rounds` and `reviewer_session` with the base
  rules.
- Added `Options.Profile` and `LayerProfile`. A profile overlays its keys after files and env, before flags. Profiles
  merge by key across layers, and overlaid keys report `profile: <name>`.
- An explicit profile option also records itself as the effective `implement.profile`.
- An unknown profile errors and lists the known profiles.
- Added `config show --profile <name>`.
- Added config tests for defaults, validation, removed keys, cross-layer profile merging, profile versus env and flag
  precedence, unknown profiles, and `ProfileConfig` keys mirroring `implement.*`.
- Updated `docs/reference/config.md` for the new keys, the profile layer, and the removed keys.

## Deviations

- `ImplementConfig.Mode`, `WorkerHarness`, and `Modes` still exist as `toml:"-"` in-process fields. Removing them in
  this phase would break the mode-based CLI, orchestrate loop, TUI, and their tests before Phase 2 can replace them.
  They are not config keys: files that set them fail, and `config show` omits them.
- New validation tests landed with Task 1, and the Task 3 tests cover merging, precedence, unknown profiles, and the
  schema mirror. The design assigned tests only to Task 3.
- `Options.Profile` writes the effective `implement.profile` when passed explicitly. The design only described the
  overlay source, but this keeps `config show --profile` and future CLI loads reporting the selected profile.
- `docs/reference/config.md` now describes the target style/profile behavior. `implement` itself still uses `--mode`
  until Phase 2 lands.

## Open issues

- The CLI still selects runs through `Implement.Mode` and `ResolveMode`. Since `Implement.Mode` no longer comes from
  config, a config file cannot default to an orchestrated run until Phase 2; only `--mode` still works.
- `implement.style`, `implement.worker`, `implement.reviewers`, and `implement.max_rounds` load and validate but are not
  read by the CLI or loop yet.
- `config.Load` applies `implement.profile`, but `implement` does not pass `Options.Profile` yet.
- `internal/tui/catalog.go` still reads `Implement.WorkerHarness`.
- Other docs (`docs/concepts/orchestrated-runs.md`, `docs/concepts/implement-sessions.md`, `README.md`, and
  `docs/reference/commands.md`) still describe modes. Their update is the Phase 2 docs task.
- The transitional fields must be deleted with the rest of the mode code. They do not affect the config schema, but
  leaving them would keep deleted concepts in the code.

## Files touched

- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/config/config_test.go`
- `internal/cli/cli.go`
- `internal/cli/config.go`
- `docs/reference/config.md`
- `changes/implement-profiles/handoffs/phase-1.md`

## Next-phase notes

- Start by replacing `internal/orchestrate/mode.go` with `roles.go` and `ResolveRoles`, and delete `Mode`, `Presets`,
  `ModeNames`, `AllModeNames`, `ResolveMode`, and the three transitional config fields together.
- Rework `internal/cli/implement.go` around `--style`, `--profile`, and `--max-rounds`; make agent flags and `--harness`
  flag-layer values for the config keys, and remove `resolveRoles` and the `ResolveMode` calls in `chooseResume`.
- Confirm profile overlays reach `ResolveRoles` through `Config.Implement`.
- Run the design's config checks: `--style orchestrated --print` with no profile, `--profile p --print`, the
  `--reviewer x --style session` conflict, and resume with saved settings.
- Old CLI, TUI, orchestrate, and watch tests that set `Implement.Mode` or `Implement.Modes` pass only because of the
  transitional fields. Update them in the same phase.

## Run log

- Mode: balanced
- Checkpoints: task-1, task-2, task-3, task-4
- Verify: passed
- Rounds used: 1 of 3
