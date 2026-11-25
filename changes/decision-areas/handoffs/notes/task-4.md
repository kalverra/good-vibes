# Task 4: Add `docs list --area` and area/replaced-by to `docs for`

## Done

- `docs list --area <name>` filters docs on `Meta.Area`, alongside `--type` and `--tag`.
- `docs for` prints an `AREA` column for decisions (`-` when empty) and appends `(replaced by adr-x)` to a replaced ADR's
  summary line.
- `docs for --json` adds `area` and `replaced_by` to each decision match, both omitted when empty, so living matches keep
  their old shape.
- Added `Scan.ReplacedBy()` in `internal/docs/lookup.go` so the CLI shares the map's live/replaced rule.
- Documented both commands in `docs/reference/commands.md` and regenerated the command table for `--area`.

## Deviations

- None.

## Open issues

- The decision table gained a column, so anything that parses `docs for` text by column position changes. No test or tool
  in this repo does; JSON is the stable surface for tools.

## Next-phase notes

- `Scan.ReplacedBy()` returns the map's own `replacedBy` result over every decision doc, so a read surface and the maps
  cannot disagree about which ADR is history. `docs area` should use it for its live counts.
- JSON field names are `area` and `replaced_by`. Reuse them if another surface grows a JSON form.
- `docs list --area` filters on `Meta.Area` without checking that the area is declared, matching `--tag`. Lint already
  fails an undeclared area when areas are declared.

## Commit

Show an ADR's area and replacement

An agent that lands on a replaced ADR paid to open it before learning it was history. Expose the area and the replacing
ids in `docs for` text and JSON, and let `docs list --area` narrow a list to one area of the map.
