# Task 1 handoff

## Done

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

## Deviations

None.

## Open issues

- `docs/reference/commands.md` still lists only `init`. Task 2 owns the command table and guide updates.
- `update` supports only `claude` links, matching init and the current validation table.

## Next-phase notes

- Update ends with `good-vibes is up to date.` after the per-file state lines.
- Regenerate docs tables and indexes after adding the `update` row and the overwrite/preservation contract to
  `docs/reference/commands.md` and `docs/guides/getting-started.md`.
- `refreshFileBytes` is a general refresh helper; reuse it rather than adding another template walk if a later command
  needs the same created/updated/unchanged reporting.
