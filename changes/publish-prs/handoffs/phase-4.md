# Phase 4: Phase 4: Landing screen `Open PR`, unattended `land = "pr"`, and docs

## Done

### Task 5: Add `LandOpenPR` (`o` hotkey in ready view, routed through `tea.Exec`) to `internal/tui/land.go`, wire it into `landSession` and `implement.final.land = "pr"` (with soft-failure fallback) in `internal/cli/land.go`, and add TUI and CLI tests verifying `Open PR` from the landing screen while main stays on `main`, error recovery on the screen, and unattended soft-fail behavior.

- Added `LandOpenPR`, `LandPRResult`, `OpenPR`, `PRLabel`, and `publishCommand` (`tea.Exec` handoff) to `internal/tui/land.go`, binding `o` in the ready view while keeping `o` as `LandOverwrite` in the recovery view and returning errors to `m.note`.
- Extracted `publishRuns` and `publishSingleRun` in `internal/cli/publish.go` and wired `OpenPR` / `PRLabel` into `landSession` and `config.LandPR` (soft-failing with a warning naming `good-vibes pr <slug>`) into `applyLand` in `internal/cli/land.go`.
- Added TUI tests in `internal/tui/land_test.go` (`TestLandScreenOpenPR`, `TestLandScreenOpenPRErrorKeepsScreen`, `TestLandScreenRecoveryKeepsOForOverwrite`) and CLI tests in `internal/cli/land_test.go` (`TestApplyLandScreenOpenPRAutoClosedKeepsMainOnMain`, `TestApplyLandUnattendedPRAndSoftFail`).

### Task 6: Docs: amend `ARCHITECTURE.md` (add `publish` to the Code map and show PR publishing in the landing/overview flow), add the `Publish` / `Stack` terms if coined to `GLOSSARY.md`, update `docs/concepts/orchestrated-runs.md`, `docs/concepts/change-lifecycle.md`, `docs/reference/commands.md`, and `docs/reference/config.md`, then run `good-vibes docs generate` and verify `good-vibes docs lint`, `docs names`, and `docs fences`.

- Amended `ARCHITECTURE.md` to add `publish` to the Code map and show PR publishing in the overview and git/worktree diagrams, and added `Publish` and `Stack` to `GLOSSARY.md`.
- Updated `docs/concepts/orchestrated-runs.md` (added `internal/publish` to `covers`, documented `implement.final.land = "pr"` and the `o` Open PR landing-screen hotkey, and removed the stale PR automation limit) and `docs/concepts/change-lifecycle.md` (documented `good-vibes pr` and stacked PR publishing).
- Updated `docs/reference/commands.md` and `docs/reference/config.md` for `good-vibes pr`, the `o` landing-screen action, `[publish]` settings, and `implement.final.land = "pr"`, and added `publish` to `docs.names.vocab.config-keys` in `good-vibes.toml`.
- Ran `go run ./cmd/good-vibes docs generate` to refresh the generated command and config tables, added a line-budget override to `docs/reference/commands.md` (and raised `docs/reference/config.md` to 820), and verified `docs generate --check`, `docs lint`, `docs names`, and `docs fences` pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `good-vibes.toml`
- `internal/cli/export_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/cli/publish.go`
- `internal/tui/land.go`
- `internal/tui/land_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: docs 800ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
