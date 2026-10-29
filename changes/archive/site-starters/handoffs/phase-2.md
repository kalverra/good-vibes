# Phase 2: The init flag

## Done

- Added `init --site mkdocs|starlight`; an unknown name fails before any file is written.
- The starter uses the existing skip-unless-`--force` writer for every file.
- `ensureGitignore` now takes extra entries and the starter supplies its build folders.
- Added tests for both starters, unknown names, and existing config files.

## Deviations

- None.

## Open issues

- The workflow cannot enable GitHub Pages. The guide says to set the Pages source once in repository
  settings.

## Files touched

- `internal/cli/init.go`
- `internal/cli/cli_test.go`
- `docs/reference/commands.md`
- `README.md`

## Next-phase notes

- Publishing steps and local preview commands belong in one guide so the README stays short.
