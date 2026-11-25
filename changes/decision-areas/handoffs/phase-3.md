# Phase 3: Phase 3: Reorganize with code

## Done

### Task 5: Add `docs area` (status, with `--json`), `docs area set`, and `docs area rename`, each all or nothing and touching only the `area` line. Docs: `reference/commands.md` for the three commands.

- `docs area` prints each declared area with its live and replaced ADR counts, then the unsorted ADR ids and each
  undeclared area name with its ids; `--json` prints the same report as `areas`, `unsorted`, and `undeclared`.
- `docs area set <area> <adr-id>...` and `docs area rename <old> <new>` validate the area and every target before
  writing, then rewrite only the `area` key through the shared front matter editor. Rename merges onto an existing area.
- The docs package gained `Scan.AreaStatus`, `Scan.SetArea`, and `Scan.RenameArea`, with tests for counts, bad ids,
  undeclared targets, no-op rewrites, merge, and byte-identical bodies.
- `tools/docgen` now lists a runnable parent command above its subcommands, so the generated docs table carries a
  `docs area [--json]` row.
- `reference/commands.md` documents the three commands and its budget was raised for the new rows and prose.

### Task 6: Add the `docs.lint.area_max_live` warning (default 25) and make `propose` print the declared areas with their summaries. Docs: `reference/config.md` key table, `reference/commands.md` for `propose`.

- Added `docs.lint.area_max_live` (default 25, `0` off) to `LintConfig`, the embedded defaults, and the config key table;
  negative values fail validation.
- Lint now warns once per declared area whose live count exceeds the cap with an `area-size` finding anchored to
  `good-vibes.toml`. The finding is always a warning, and replaced ADRs do not count toward the cap.
- `docs area` flags an over-cap area in a fourth `OVER` column (`over` or `-`), and `--json` carries `over_cap` on each
  area. `Scan` now carries `AreaMaxLive` from config so the status and lint use one number.
- `propose` prints the declared areas and their summaries after it writes the proposal, and prints nothing extra when no
  areas are declared.

## Deviations

### Task 5

- None in the approach. The status report does not yet flag an area over the live cap because
  `docs.lint.area_max_live` is the next task; the counts it needs are already in place.

### Task 6

- The design says `docs area` shows "a flag when live count passes the cap" but does not name the column or JSON field. I
  used `OVER` in the text table and `over_cap` in JSON, matching the existing snake_case read surface (`replaced_by`).
- Task 5 deferred the over-cap flag to this task, so the flag landed here rather than with the status command.
- The design names neither the lint rule nor its message. I used `area-size` and a message that names the area, its live
  count, the cap, and the config table to edit.

## Open issues

### Task 5

- Task 6 should add the over-cap flag to `docs.AreaCount` and the text/JSON status output when it adds
  `docs.lint.area_max_live` (default 25).
- `AreaStatus` lists a non-slug area name as undeclared, while the maps put those ADRs in the `unsorted` bucket. This
  keeps the id visible so `set` or `rename` can fix it, but the two views can disagree about which bucket holds it.
- `set` and `rename` validate every argument and read every target before writing. A rare I/O failure partway through
  the writes can leave earlier files updated; the design asks for validation before writing, not a cross-file
  transaction.

### Task 6

- The cap counts live ADRs only; an area's replaced ADRs still appear in its map and in the status count but never push it
  over. That matches the design's "live count", and Phase 4 should not expect replaced history to trigger a split.
- `propose` prints the area list even when `--area` was passed, since the list is also a chance to confirm the choice.

## Next-phase notes

### Task 5

- `internal/docs/areaops.go` holds the report and the two rewrites. `writeArea` reads every file first and calls
  `setFrontMatterKey`, so a caller never partially validates a bad id.
- `Scan.AreaStatus` uses `Scan.ReplacedBy`, the same live rule as the maps and `docs for`. Keep using it for any new
  count.
- `areaNameList` is a small generic sorted-keys helper in `areaops.go`; `config.DocsConfig.AreaNames` remains the
  config-side equivalent.
- `tools/docgen` now emits runnable parents. Any future parent command with a `RunE` and children gets its own row
  without another docgen change.

### Task 6

- `docs area` and lint both read the cap through `Scan.AreaMaxLive`, populated from `Tree.Config.Lint.AreaMaxLive`. A test
  that builds a `Scan` by hand gets a zero cap, which is off.
- The lint rule is `area-size` in `internal/docs/areas.go`; it calls `Scan.AreaStatus` and compares `Live` directly, so it
  cannot drift from the status report's live rule.
- `docs lint` exits zero on this warning alone; only `SeverityError` findings fail.
- Phase 4 backfills `area` on every ADR. Until the repo declares areas, neither the lint rule nor the `propose` list
  appears here.

## Files touched

- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/docs_area_test.go`
- `internal/cli/docs_cmds.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/areaops.go`
- `internal/docs/areaops_test.go`
- `internal/docs/areas.go`
- `internal/docs/areas_test.go`
- `internal/docs/lint.go`
- `internal/docs/tree.go`
- `tools/docgen/main.go`
- `tools/docgen/main_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: lint 9.9s, markdown 100ms, test 1m8s, tidy 0s, docs 1.3s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
