# Task 3

## Done

- Decision maps now sort every ADR list by `closed` date newest first, ties by id, and undated ADRs last. The order
  applies to the flat decision map, the main map when ADRs are listed inline, area live and replaced lists, and nav.
- Each ADR map line now carries its close date: `- [Title](file.md) (2026-11-25): summary`. An undated ADR keeps the
  old line shape without the parenthetical.
- Added a map test with dated, tied, older, and undated ADRs in both the flat map and an area map.
- Updated `concepts/living-docs.md` to describe the order and the date on each line.

## Deviations

None.

## Open issues

The repo's committed `docs/decisions/llms.txt` is still the old flat map, and only `decision-areas` carries `closed`.
The Phase 3 backfill task runs `good-vibes docs index` after dating every ADR, so the tracked maps stay untouched until
then.

## Next-phase notes

The lookup task can reuse the unexported `newestFirst` comparator in `internal/docs/index.go` when ordering `docs for`
decisions. Its fixtures should set `closed` on every decision, or the order falls back to id after the dated docs.

## Commit

Sort ADR maps newest first and show dates

An ADR map is what a reader scans to find the latest decision, so the order and each line now carry the close date. Ties
fall back to the id, and historical ADRs without a date stay visible at the end until the backfill fills them in.
