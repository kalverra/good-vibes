# Phase 2: Phase 2: Use the date

## Done

### Task 3: Sort every ADR list newest first, ties by id and undated last, and show the date on each ADR map line, in the flat map and in each area map. Docs: `concepts/living-docs.md` where it describes the decision maps.

- Decision maps now sort every ADR list by `closed` date newest first, ties by id, and undated ADRs last. The order
  applies to the flat decision map, the main map when ADRs are listed inline, area live and replaced lists, and nav.
- Each ADR map line now carries its close date: `- [Title](file.md) (2026-11-25): summary`. An undated ADR keeps the
  old line shape without the parenthetical.
- Added a map test with dated, tied, older, and undated ADRs in both the flat map and an area map.
- Updated `concepts/living-docs.md` to describe the order and the date on each line.

### Task 4: Add `docs list --since` and `--ticket`, and order `docs for` decisions newest first with `closed` in text and JSON. Docs: `reference/commands.md` for both commands.

- `docs list` takes `--since <YYYY-MM-DD>`, which keeps docs closed on or after the date and drops docs with no
  `closed`, and `--ticket <key>`, which matches a ticket with or without its `<system>:` prefix. Both combine with
  `--type`, `--tag`, and `--area`.
- `docs for` orders decisions newest first, ties by id, and undated ADRs last. The order also survives `--git` matches.
- The `docs for` decision table shows a `CLOSED` column (`-` when undated), and JSON decisions carry `closed`.
- Added a CLI test with dated, tied, older, and undated ADRs covering both list filters, the combined filters, the
  lookup order, and the text and JSON close dates.
- Updated `reference/commands.md` prose and regenerated its command table.

## Deviations

None.

## Open issues

### Task 3

The repo's committed `docs/decisions/llms.txt` is still the old flat map, and only `decision-areas` carries `closed`.
The Phase 3 backfill task runs `good-vibes docs index` after dating every ADR, so the tracked maps stay untouched until
then.

### Task 4

The existing ADR warnings from tasks 1 and 2 are unchanged: most committed ADRs still lack `closed`, and some have short
summaries. The Phase 3 backfill command and run clear them.

## Next-phase notes

### Task 3

The lookup task can reuse the unexported `newestFirst` comparator in `internal/docs/index.go` when ordering `docs for`
decisions. Its fixtures should set `closed` on every decision, or the order falls back to id after the dated docs.

### Task 4

`docs.CloseDateLayout` is now exported so the `docs dates` command can parse and write the same `YYYY-MM-DD` format lint
checks. `docs.SortDecisions` wraps the map comparator for any other read surface that needs newest-first decisions.

## Files touched

- `docs/concepts/living-docs.md`
- `docs/reference/commands.md`
- `internal/cli/docs_cmds.go`
- `internal/cli/docs_for_test.go`
- `internal/docs/decisionmeta.go`
- `internal/docs/index.go`
- `internal/docs/index_areas_test.go`
- `internal/docs/lookup.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 10s, markdown 100ms, test 1m8.1s, tidy 0s, docs 1.3s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
