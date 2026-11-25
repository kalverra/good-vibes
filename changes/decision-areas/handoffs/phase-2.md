# Phase 2: Phase 2: Build the two-level map

## Done

### Task 3: Render the top map and one `areas/<area>.txt` per area when areas are declared, split into live and replaced ADRs with an `unsorted` bucket, keep the flat map when none are declared, and make `docs index` delete orphan area maps and `StaleIndexes` report them. Amend the glossary: redefine **ADR map** as the generated top map plus one map per area, and add the **Area** term. Docs: `concepts/living-docs.md` where it describes the decision map.

- When `docs.areas` is declared, `docs/decisions/llms.txt` is now a top map with one line per area (title, summary, live
  and replaced counts, link) and each `docs/decisions/areas/<area>.txt` lists that area's ADRs, live first then replaced,
  each replaced ADR naming the ADR that replaced it.
- ADRs with no area land in `areas/unsorted.txt`, sorted last in the top map; ADRs sort by id inside each area.
- With no declared areas the decision map is byte-for-byte the old flat `<dir>/llms.txt`.
- `docs index` deletes every `.txt` in an own-map type's `areas/` folder that the current scan would not write, and
  `StaleIndexes` reports those orphans before other drift.
- Amended the glossary's **ADR map** entry, added the **Area** term, and described the two-level map in
  `docs/concepts/living-docs.md`.

### Task 4: Add `docs list --area <name>` and show the area, and `(replaced by <id>)` on a replaced ADR, in `docs for` text and JSON. Docs: `reference/commands.md` for both commands.

- `docs list --area <name>` filters docs on `Meta.Area`, alongside `--type` and `--tag`.
- `docs for` prints an `AREA` column for decisions (`-` when empty) and appends `(replaced by adr-x)` to a replaced ADR's
  summary line.
- `docs for --json` adds `area` and `replaced_by` to each decision match, both omitted when empty, so living matches keep
  their old shape.
- Added `Scan.ReplacedBy()` in `internal/docs/lookup.go` so the CLI shares the map's live/replaced rule.
- Documented both commands in `docs/reference/commands.md` and regenerated the command table for `--area`.

## Deviations

### Task 3

- The design says a type with `own_map` gets area maps, but only decision docs can carry `area`. Area maps therefore
  apply to the decision type; other own-map types keep their flat map.
- The design does not name a shape for each line, so the top map reads
  `- [Herdr](areas/herdr.txt): summary. 3 live, 1 replaced.` and an area map uses `## Live` / `## Replaced`.
- The design does not say what to do with an undeclared area whose name is not a valid slug. Those ADRs fall into
  `unsorted`, so an arbitrary `area` value cannot write outside the `areas/` folder.

### Task 4

- None.

## Open issues

### Task 3

- Declared areas with no ADR get no map and no top-map line. They stay invisible until an ADR claims them, which matches
  "one map per area that has an ADR" but may surprise someone who just declared an area.
- `unsorted` is a reserved bucket name, but config does not forbid declaring an area called `unsorted`. A project that
  does would merge that area with the no-area bucket.
- Area map shape is not enforced by a command contract yet; Phase 3's `docs area` counts must keep using the same live
  definition (no other ADR lists this id in `replaces`).

### Task 4

- The decision table gained a column, so anything that parses `docs for` text by column position changes. No test or tool
  in this repo does; JSON is the stable surface for tools.

## Next-phase notes

### Task 3

- `Scan.Areas` is populated from `config.DocsConfig.Areas`, so read surfaces can tell declared from undeclared names
  without reloading config.
- `replacedBy(docs []*Doc)` in `internal/docs/index.go` is the shared live/replaced computation. `docs for` can call it
  directly from the same package; `docs list --area` should filter on `Meta.Area`.
- `areaBuckets`, `areaMapDir`, and `areaLink` are package helpers the read surfaces can reuse for counts and links.
- The golden files are `internal/docs/testdata/areas-top.txt`, `areas-docs.txt`, `areas-herdr.txt`, `areas-runs.txt`, and
  `areas-unsorted.txt`; extend them rather than inline strings when the map shape changes.
- Orphan cleanup runs for every own-map type, so adding a second own-map type does not need a change here.

### Task 4

- `Scan.ReplacedBy()` returns the map's own `replacedBy` result over every decision doc, so a read surface and the maps
  cannot disagree about which ADR is history. `docs area` should use it for its live counts.
- JSON field names are `area` and `replaced_by`. Reuse them if another surface grows a JSON form.
- `docs list --area` filters on `Meta.Area` without checking that the area is declared, matching `--tag`. Lint already
  fails an undeclared area when areas are declared.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/living-docs.md`
- `docs/reference/commands.md`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/cli/docs_for_test.go`
- `internal/docs/index.go`
- `internal/docs/index_areas_test.go`
- `internal/docs/lookup.go`
- `internal/docs/testdata/areas-docs.txt`
- `internal/docs/testdata/areas-herdr.txt`
- `internal/docs/testdata/areas-runs.txt`
- `internal/docs/testdata/areas-top.txt`
- `internal/docs/testdata/areas-unsorted.txt`
- `internal/docs/tree.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 10.3s, markdown 100ms, test 1m18.6s, tidy 0s, docs 1.7s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
