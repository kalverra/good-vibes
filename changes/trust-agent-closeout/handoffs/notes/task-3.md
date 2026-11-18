# Task 3

## Done

- Replaced `CloseoutConfig.Draft` (`toml:"draft"`) with `CloseoutConfig.Enabled` (`toml:"enabled"`) in `internal/config/config.go` and updated its struct and field comments.
- Updated `[implement.closeout]` in `internal/config/defaults.toml` and `internal/templates/files/config.toml` from `draft = true` to `enabled = true` with updated comments.
- Updated `internal/config/config_test.go` to assert `got.Config.Implement.Closeout.Enabled` and `"implement.closeout.enabled"` in `TestKeysListsSchema`.
- Updated `Closeout.Draft` field references to `Closeout.Enabled` in `internal/orchestrate/closeout.go`, `internal/orchestrate/closeout_test.go`, and `internal/orchestrate/run_test.go` so the repository compiles and passes tests.

## Deviations

- Updated `r.opts.Config.Implement.Closeout.Draft` / `cfg.Implement.Closeout.Draft` references to `.Enabled` in `internal/orchestrate/closeout.go` (`L65`), `internal/orchestrate/closeout_test.go`, and `internal/orchestrate/run_test.go` (`L479`). Removing `CloseoutConfig.Draft` in `internal/config/config.go` would otherwise break compilation of `internal/orchestrate` before Task 4 runs.

## Open issues

- `docs/reference/config.md` still documents `implement.closeout.draft` until Phase 3 regenerates the config reference.
- `internal/orchestrate` still uses `CloseoutDrafted`, `draft: true` prompts, and `change.CloseoutIsDraft` until Task 4.

## Next-phase notes

- Task 4 can build directly on `cfg.Implement.Closeout.Enabled` without needing to touch `internal/config`.
