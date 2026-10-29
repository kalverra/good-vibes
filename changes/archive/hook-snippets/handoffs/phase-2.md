# Phase 2: Hook snippets

## Done

- Added lefthook, pre-commit, and husky snippets under `internal/templates/files/hooks`.
- Added the hook catalog and `hooks print`, with all three when no manager is named and an error listing the
  supported names.
- Added CLI tests and golden files.

## Deviations

- The husky snippet holds both files under destination comments. A single husky file cannot express both
  stages.

## Open issues

- A future manager means a new snippet file and a catalog entry; no command change.

## Files touched

- `internal/templates/files/hooks/**`
- `internal/templates/hooks.go`
- `internal/templates/testdata/golden/hooks/**`
- `internal/cli/hooks.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `docs/reference/commands.md`
- `README.md`

## Next-phase notes

- The guide should say the snippet is pasted, never written by the binary.
