# Phase 2: Phase 2: Update config, orchestration, and prompts to write final close-outs

## Done

### Task 3: Replace `CloseoutConfig.Draft` (`implement.closeout.draft`) with `CloseoutConfig.Enabled` (`implement.closeout.enabled`, default `true`) in `internal/config/config.go` and `internal/config/defaults.toml`, and update `internal/config/config_test.go` and `internal/templates/files/config.toml`.

- Replaced `CloseoutConfig.Draft` (`toml:"draft"`) with `CloseoutConfig.Enabled` (`toml:"enabled"`) in `internal/config/config.go` and updated its struct and field comments.
- Updated `[implement.closeout]` in `internal/config/defaults.toml` and `internal/templates/files/config.toml` from `draft = true` to `enabled = true` with updated comments.
- Updated `internal/config/config_test.go` to assert `got.Config.Implement.Closeout.Enabled` and `"implement.closeout.enabled"` in `TestKeysListsSchema`.
- Updated `Closeout.Draft` field references to `Closeout.Enabled` in `internal/orchestrate/closeout.go`, `internal/orchestrate/closeout_test.go`, and `internal/orchestrate/run_test.go` so the repository compiles and passes tests.

### Task 4: Rename `CloseoutDrafted` to `CloseoutWritten` in `internal/orchestrate/state.go`, update `CloseoutLine` and `writeCloseout` / `closeoutRepairPrompt` in `internal/orchestrate/closeout.go` (plus `internal/orchestrate/run.go` and `internal/orchestrate/prompts/closeout.md`) to write `closeout.md` without `draft: true` and keep any pre-existing file when not resuming, and update `internal/orchestrate/closeout_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_test.go`, and `internal/cli/cli_test.go`.

- Renamed `CloseoutDrafted` (`"drafted"`) to `CloseoutWritten` (`"written"`) in `internal/orchestrate/state.go` and updated `CloseoutState` and `Run.Closeout` comments.
- Updated `CloseoutLine`, `writeCloseout` (renamed from `draftCloseout`), `closeoutRepairPrompt`, `closeoutTurn`, `runCloseout`, and related messages in `internal/orchestrate/closeout.go` and `internal/orchestrate/run.go` to render `"written"` / `"not written"`, drop `draft: true` instructions, and keep any pre-existing `closeout.md` when `!resuming`.
- Updated `internal/orchestrate/prompts/closeout.md` to instruct the worker to write `# Close-out` without `draft: true` front matter.
- Updated `internal/orchestrate/closeout_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_test.go`, and `internal/cli/cli_test.go` (`TestStatusShowsTheCloseoutState`) for `CloseoutWritten`, `"written"` / `"not written"`, and non-draft close-out fixtures.

## Deviations

### Task 3

- Updated `r.opts.Config.Implement.Closeout.Draft` / `cfg.Implement.Closeout.Draft` references to `.Enabled` in `internal/orchestrate/closeout.go` (`L65`), `internal/orchestrate/closeout_test.go`, and `internal/orchestrate/run_test.go` (`L479`). Removing `CloseoutConfig.Draft` in `internal/config/config.go` would otherwise break compilation of `internal/orchestrate` before Task 4 runs.

## Open issues

### Task 3

- `docs/reference/config.md` still documents `implement.closeout.draft` until Phase 3 regenerates the config reference.
- `internal/orchestrate` still uses `CloseoutDrafted`, `draft: true` prompts, and `change.CloseoutIsDraft` until Task 4.

### Task 4

- `internal/change/closeout.go` (`CloseoutDraftKey`, `IsDraft`, `CloseoutIsDraft`) and `internal/change/done.go` (`closeoutDraftProblem`) are still present from Phase 1's deferral, and `TestDoneRefusesDraftCloseout` in `internal/cli/cli_test.go` still asserts draft refusal. Now that `internal/orchestrate` no longer calls `change.CloseoutIsDraft`, those can be removed when Phase 1/3 cleans up `internal/change` and `internal/change/closeout_guide.md`.
- `internal/change/closeout_guide.md` still mentions `draft: true` until Phase 3 updates it, so `TestRunWritesCloseout` asserts `!strings.Contains(prompt, "---\ndraft: true\n---")` rather than `"draft: true"`.

## Next-phase notes

### Task 3

- Task 4 can build directly on `cfg.Implement.Closeout.Enabled` without needing to touch `internal/config`.

### Task 4

- `internal/orchestrate` and `internal/cli` no longer reference `change.CloseoutIsDraft`.

## Files touched

- `internal/cli/cli_test.go`
- `internal/cli/implement_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/prompts/closeout.md`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/templates/files/config.toml`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint reused, test 55.6s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 1
