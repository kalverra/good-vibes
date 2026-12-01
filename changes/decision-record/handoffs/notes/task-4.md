# Task 4

## Done

- `docs.ListFilter` with `Match` and `Scan.List` now owns the `docs list` filter rules; a doc with no front matter
  never matches, and a malformed closed date is dropped under `Since`.
- `docs.TicketMatches` holds the exact-or-`<system>:key` rule.
- `cli/docs_cmds.go` builds a `ListFilter` from the flags and prints `scan.List(filter)`; `parseSince` calls
  `docs.ParseDate` and keeps the `invalid --since` error text.
- Deleted `ticketMatches` and `closedOnOrAfter` from `cli`.
- Table tests cover `TicketMatches`, `ListFilter.Match` on each field and combinations, and `Scan.List` order.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `appendGitHistoryMatches` in `cli/docs_cmds.go` still filters with `doc.NoFrontMatter || doc.Meta.Type != "decision"`
  and builds its own slug map. The later task moves it onto `scan.AddHistoryMatches` and `docs.IsADR`.
- `docs dates` still plans in the CLI over `scan.MissingClosed()` and `repo.FirstAddedDate`; the later task moves that
  onto `Scan.PlanDates`.
- `parseSince` keeps the CLI's `invalid --since %q: use YYYY-MM-DD` wrapper rather than surfacing `docs.ParseDate`'s
  message directly.

## Commit

Move docs list filtering into the record

The list flags map one to one onto a ListFilter, so the filter rule lives beside
the doc type instead of in the CLI. ParseDate also replaces the remaining CLI
date parse, leaving one YYYY-MM-DD rule.
