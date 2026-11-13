# Task 1: Link a ticket to a change

## Done

- Added `change.TicketRef` with `ParseTicketRef`, `TicketRef.String`, `NormalizeTickets`, and `Meta.TicketProblems` in
  `internal/change/ticket.go`. A reference is `<system>:<key>`; the system is a lowercase config name and the key starts
  with a letter or digit and uses letters, digits, and `-_.:/+#`.
- Added `Meta.Tickets []string` (`tickets:` front matter) and a `Tickets` field on `templates.Data`. The proposal
  template writes `tickets: [a, b]` only when the list is non-empty.
- Added `propose --ticket` as a repeatable, comma-separated flag. It trims, validates, and de-duplicates, and keeps the
  list order.
- `status <slug>` prints one `ticket: <ref>` line per link, after the dependency lines. `check` adds a `tickets` error
  for each malformed entry.
- Updated `docs/reference/commands.md` and `docs/concepts/change-lifecycle.md`.

## Deviations

- The design said the key has no whitespace and no leading `-`. The parser is slightly stricter: the key must start with
  a letter or digit and may use only letters, digits, and `-_.:/+#`. That keeps the front-matter flow list, a URL
  template, and an argv fetcher safe from commas, quotes, and brackets. The design's Approach sentence now says this.
- `TicketRef.String` and `NormalizeTickets` store the canonical `system:key`, so an entry with surrounding spaces is
  written trimmed. The design's "as written" line did not cover trimming.

## Open issues

- No `[tickets.<system>]` config or `internal/ticket` fetcher exists yet. `check` does not warn about an unknown system
  yet; that warning belongs to Phase 2, along with the URL suffix in `status`.
- `status --json` and the Herdr feed do not carry tickets. Nothing in the task asked for it, but a panel reader that
  wants the links needs a feed field added in a later change or phase.
- `NormalizeTickets` is exported so the Phase 1 `ticket --add/--remove` task can reuse the validation and de-duplication.

## Next-phase notes

- Read tickets from `proposal.Meta.Tickets`; `change.TicketRef` parsing is the only validation seam.
- For the `ticket` command, wrap `--add`/`--remove` errors with the flag name, as `propose` wraps `--ticket`.
- Phase 2's `check` warning can extend `Meta.TicketProblems` or add a second method that takes the configured systems;
  `TicketProblems` currently reports only malformed entries.
