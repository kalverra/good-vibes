# Phase 3: Phase 3: Report uncovered code

## Done

### Task 4: Add `docs.coverage.ignore` with its defaults and `good-vibes docs coverage`, which lists code directories no `covers` entry reaches; run `good-vibes docs generate` for `docs/reference/commands.md` and the config keys table, and describe the report in `docs/reference/config.md` and `docs/concepts/living-docs.md`

- Added `docs.coverage.ignore` as `config.CoverageConfig` with the default globs
  `["**/testdata", "**/testdata/**", "vendor/**", "node_modules/**"]`, config validation, and a defaults.toml table.
- Added `Repo.TrackedFiles` and `good-vibes docs coverage`, backed by `Scan.Coverage`. It prints the tracked code
  directories no `covers` entry reaches, then `N of M code directories have no doc`, and always exits 0.
- Coverage skips the docs root, the change folder, hidden folders at any depth, and `docs.coverage.ignore` globs. A
  directory entry covers itself and everything under it; a file entry covers the directory that holds it. Decision docs
  never count.
- Added tests for the report, ignore defaults and validation, tracked-file lookup, and the CLI command.
- Regenerated `docs/reference/commands.md` and the config keys table, documented the report in
  `docs/reference/config.md` and `docs/concepts/living-docs.md`, and refreshed `docs/llms.txt` after `check` flagged it
  stale.

## Deviations

### Task 4

- The design did not name a git helper for the report. I added `Repo.TrackedFiles` rather than shelling out from
  `internal/docs`, so all doc logic in `coverage.go` stays a pure function over a file list.
- A configured `docs.coverage.ignore = []` falls back to the default list through `CoverageConfig.Ignores`. That matches
  the other empty-list config defaults such as `docs.names.path_ignore`; an explicit list still replaces the default.

## Open issues

### Task 4

- No doc in this repo has `covers` yet, so `good-vibes docs coverage` currently prints every code directory (43 of 43).
  The phase that maps the docs should drop that count to only the directories the project chooses to leave unmapped.
- Template and skill folders under `internal/templates` count as code directories because they hold tracked files
  directly. A doc covering `internal/templates` would silence them without listing each subfolder.
- The default ignore list is materialized in defaults.toml, so `good-vibes config show` shows it rather than an empty
  list. `CoverageConfig.Ignores` keeps programmatic configs working.

## Next-phase notes

### Task 4

- Run `good-vibes docs coverage` after adding `covers` entries to find what a doc still misses. Coverage treats a
  missing entry as covering nothing, so a stale entry never hides a directory.
- `good-vibes check` now includes the new generated config key row; rerun `good-vibes docs generate` after any change to
  the `CoverageConfig` tag or defaults.toml line.
- The `docs/llms.txt` diff also picks up the previously stale `generated-docs` ADR line; that is `docs index` catching
  up, not part of the coverage report.

## Files touched

- `docs/concepts/living-docs.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/coverage.go`
- `internal/docs/coverage_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/gitx_test.go`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: lint 7.2s, test 44.5s, docs 2s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
