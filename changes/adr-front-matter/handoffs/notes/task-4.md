# Task 4

## Done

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

The existing ADR warnings from tasks 1 and 2 are unchanged: most committed ADRs still lack `closed`, and some have short
summaries. The Phase 3 backfill command and run clear them.

## Next-phase notes

`docs.CloseDateLayout` is now exported so the `docs dates` command can parse and write the same `YYYY-MM-DD` format lint
checks. `docs.SortDecisions` wraps the map comparator for any other read surface that needs newest-first decisions.

## Commit

Add docs list filters and order docs for

A reader needs to find decisions by close date and ticket without opening every ADR, and the lookup should put the
newest decision first. The shared date layout and newest-first comparator keep the filters and the maps consistent.
