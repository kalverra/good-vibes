# Task 5 handoff

## Done

- `docs area` prints each declared area with its live and replaced ADR counts, then the unsorted ADR ids and each
  undeclared area name with its ids; `--json` prints the same report as `areas`, `unsorted`, and `undeclared`.
- `docs area set <area> <adr-id>...` and `docs area rename <old> <new>` validate the area and every target before
  writing, then rewrite only the `area` key through the shared front matter editor. Rename merges onto an existing area.
- The docs package gained `Scan.AreaStatus`, `Scan.SetArea`, and `Scan.RenameArea`, with tests for counts, bad ids,
  undeclared targets, no-op rewrites, merge, and byte-identical bodies.
- `tools/docgen` now lists a runnable parent command above its subcommands, so the generated docs table carries a
  `docs area [--json]` row.
- `reference/commands.md` documents the three commands and its budget was raised for the new rows and prose.

## Deviations

- None in the approach. The status report does not yet flag an area over the live cap because
  `docs.lint.area_max_live` is the next task; the counts it needs are already in place.

## Open issues

- Task 6 should add the over-cap flag to `docs.AreaCount` and the text/JSON status output when it adds
  `docs.lint.area_max_live` (default 25).
- `AreaStatus` lists a non-slug area name as undeclared, while the maps put those ADRs in the `unsorted` bucket. This
  keeps the id visible so `set` or `rename` can fix it, but the two views can disagree about which bucket holds it.
- `set` and `rename` validate every argument and read every target before writing. A rare I/O failure partway through
  the writes can leave earlier files updated; the design asks for validation before writing, not a cross-file
  transaction.

## Next-phase notes

- `internal/docs/areaops.go` holds the report and the two rewrites. `writeArea` reads every file first and calls
  `setFrontMatterKey`, so a caller never partially validates a bad id.
- `Scan.AreaStatus` uses `Scan.ReplacedBy`, the same live rule as the maps and `docs for`. Keep using it for any new
  count.
- `areaNameList` is a small generic sorted-keys helper in `areaops.go`; `config.DocsConfig.AreaNames` remains the
  config-side equivalent.
- `tools/docgen` now emits runnable parents. Any future parent command with a `RunE` and children gets its own row
  without another docgen change.

## Commit

Add docs area status, set, and rename

Let an agent survey ADR areas and move ADRs between them, with every
target checked before any file changes.
