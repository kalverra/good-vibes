# Task 6

## Done

- Added `docs.lint.area_max_live` (default 25, `0` off) to `LintConfig`, the embedded defaults, and the config key table;
  negative values fail validation.
- Lint now warns once per declared area whose live count exceeds the cap with an `area-size` finding anchored to
  `good-vibes.toml`. The finding is always a warning, and replaced ADRs do not count toward the cap.
- `docs area` flags an over-cap area in a fourth `OVER` column (`over` or `-`), and `--json` carries `over_cap` on each
  area. `Scan` now carries `AreaMaxLive` from config so the status and lint use one number.
- `propose` prints the declared areas and their summaries after it writes the proposal, and prints nothing extra when no
  areas are declared.

## Deviations

- The design says `docs area` shows "a flag when live count passes the cap" but does not name the column or JSON field. I
  used `OVER` in the text table and `over_cap` in JSON, matching the existing snake_case read surface (`replaced_by`).
- Task 5 deferred the over-cap flag to this task, so the flag landed here rather than with the status command.
- The design names neither the lint rule nor its message. I used `area-size` and a message that names the area, its live
  count, the cap, and the config table to edit.

## Open issues

- The cap counts live ADRs only; an area's replaced ADRs still appear in its map and in the status count but never push it
  over. That matches the design's "live count", and Phase 4 should not expect replaced history to trigger a split.
- `propose` prints the area list even when `--area` was passed, since the list is also a chance to confirm the choice.

## Next-phase notes

- `docs area` and lint both read the cap through `Scan.AreaMaxLive`, populated from `Tree.Config.Lint.AreaMaxLive`. A test
  that builds a `Scan` by hand gets a zero cap, which is off.
- The lint rule is `area-size` in `internal/docs/areas.go`; it calls `Scan.AreaStatus` and compares `Live` directly, so it
  cannot drift from the status report's live rule.
- `docs lint` exits zero on this warning alone; only `SeverityError` findings fail.
- Phase 4 backfills `area` on every ADR. Until the repo declares areas, neither the lint rule nor the `propose` list
  appears here.

## Commit

Add area size cap and propose area list

The ADR map needs a signal before one area grows back into the flat map this change replaced. Lint now warns when an
area's live count passes a configurable cap, and `propose` shows the declared areas so a new proposal picks a valid one
without opening the config.
