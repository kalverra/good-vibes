# Phase 1: Phase 1: Add the repository update path

## Done

### Task 1: Add and register `good-vibes update [--harness claude]`, refresh only managed agent instructions and repo skills, preserve project-owned files, and cover replacement, legacy migration, linking, no-harness, idempotence, and errors through the CLI harness.

- Added `good-vibes update [--harness claude]` in `internal/cli/init.go` and registered it in the setup group.
  `runUpdate` refreshes the managed AGENTS.md block, migrates legacy bare skills, replaces repo skills, and optionally
  relinks the selected harness. It never calls the config, lint-config, high-level-doc, site, ignore-file, or directory
  writers.
- Generalized `writeSkills` with a refresh choice. Init keeps create-or-skip. Update uses `refreshFileBytes`, which
  reports `created`, `updated`, or `unchanged` and returns read/write errors with the path.
- Update's writer runs with forced replacement so migration and `--harness` relink an existing harness entry instead of
  skipping it.
- Added `internal/cli/update_test.go` through the CLI harness: byte-for-byte preservation of project-owned files,
  stale agent block and skill replacement, legacy migration to the latest prefixed skill, harness relinking and
  no-harness behavior, idempotence, missing-skill creation, invalid-harness failure before writes, and skill read
  errors.
- The existing init and `--force` test suites are unchanged and still pass.

### Task 2: Docs: document the update path and its overwrite/preservation contract in `docs/reference/commands.md` and `docs/guides/getting-started.md`, refresh generated command tables and indexes, and run the full checks.

- Added an `update` paragraph to `docs/reference/commands.md` covering its refresh set, `created`/`updated`/`unchanged`
  reporting, legacy migration, the replaced hand edits, the byte-for-byte preserved project files, and the optional
  `--harness claude` relink.
- Added an "Update an existing repo" section to `docs/guides/getting-started.md` with the command, the same
  overwrite/preservation contract, and the harness flag.
- Regenerated the generated setup command table, which now lists `good-vibes update [--harness <name>]`, and refreshed
  the docs indexes; no other generated output changed.
- Ran `golangci-lint run ./... --fix`, `go test ./...`, the embedded-mod check, `docs generate --check`, `docs lint`,
  `docs fences`, and `good-vibes check update-command`; all pass.

## Deviations

None.

## Open issues

### Task 1

- `docs/reference/commands.md` still lists only `init`. Task 2 owns the command table and guide updates.
- `update` supports only `claude` links, matching init and the current validation table.

## Next-phase notes

### Task 1

- Update ends with `good-vibes is up to date.` after the per-file state lines.
- Regenerate docs tables and indexes after adding the `update` row and the overwrite/preservation contract to
  `docs/reference/commands.md` and `docs/guides/getting-started.md`.
- `refreshFileBytes` is a general refresh helper; reuse it rather than adding another template walk if a later command
  needs the same created/updated/unchanged reporting.

### Task 2

- The design's approach and risks still match the implementation and docs; no correction was needed.

## Files touched

- `docs/guides/getting-started.md`
- `docs/reference/commands.md`
- `internal/cli/cli.go`
- `internal/cli/init.go`
- `internal/cli/update_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: docs 400ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
