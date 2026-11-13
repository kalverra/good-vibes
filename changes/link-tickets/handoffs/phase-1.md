# Phase 1: Phase 1: Link a ticket to a change

## Done

### Task 1: Add `Meta.Tickets`, `TicketRef` parsing, and the `--ticket` flag on `propose`, with the template omitting the key when empty. `status` shows the links and `check` flags malformed refs. Docs: update `docs/reference/commands.md` and `docs/concepts/change-lifecycle.md`.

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

### Task 2: Add `good-vibes ticket <slug> --add/--remove` to edit the list, with the same validation and de-duplication.

- Added `change.AddTickets` and `change.RemoveTickets` in `internal/change/ticket.go`. Both validate and de-duplicate the
  whole list through `NormalizeTickets`, keep the existing order, and append new references last. `RemoveTickets` fails
  when a reference is not linked so a typo does not pass silently.
- Added `good-vibes ticket <slug> [--add <refs>] [--remove <refs>]`. Both flags are repeatable and comma-separated. With
  no flags it prints one `ticket: <ref>` line per link. A run that passes both removes first, then adds, saves once, and
  prints the resulting list, or `<slug>: no tickets` when the list is empty.
- Removing the last link drops `tickets` from the front matter, because the empty slice stays behind `omitempty`.
- A malformed existing entry or a bad flag value fails before `Save`, so a failed edit leaves the proposal untouched.
- Added unit tests for both helpers, a CLI add/remove/list test, and updated `docs/reference/commands.md` and
  `docs/concepts/change-lifecycle.md`.

## Deviations

### Task 1

- The design said the key has no whitespace and no leading `-`. The parser is slightly stricter: the key must start with
  a letter or digit and may use only letters, digits, and `-_.:/+#`. That keeps the front-matter flow list, a URL
  template, and an argv fetcher safe from commas, quotes, and brackets. The design's Approach sentence now says this.
- `TicketRef.String` and `NormalizeTickets` store the canonical `system:key`, so an entry with surrounding spaces is
  written trimmed. The design's "as written" line did not cover trimming.

### Task 2

- The design did not say what a remove of an absent reference does. The command errors with
  `--remove: ticket <ref> is not linked` instead of silently doing nothing or rewriting a typo into the list.
- The design did not say what `good-vibes ticket <slug>` does before Phase 2 adds fetching. It prints the stored
  references, one per line, and prints nothing when there are none. Phase 2 replaces this branch with fetched context.

## Open issues

### Task 1

- No `[tickets.<system>]` config or `internal/ticket` fetcher exists yet. `check` does not warn about an unknown system
  yet; that warning belongs to Phase 2, along with the URL suffix in `status`.
- `status --json` and the Herdr feed do not carry tickets. Nothing in the task asked for it, but a panel reader that
  wants the links needs a feed field added in a later change or phase.
- `NormalizeTickets` is exported so the Phase 1 `ticket --add/--remove` task can reuse the validation and de-duplication.

### Task 2

- No fetcher exists yet, so `ticket <slug>` does not run a command and its exit code is always 0 only because every path
  succeeds. Phase 2 adds the fetch-failure rule.
- The command edits the proposal in the main changes tree. It has no guard for an unfinished run worktree, the way
  `design` has, so a ticket edit during a run lands on main rather than in the run's copy.
- `status --json` and the Herdr feed still do not carry tickets.

## Next-phase notes

### Task 1

- Read tickets from `proposal.Meta.Tickets`; `change.TicketRef` parsing is the only validation seam.
- For the `ticket` command, wrap `--add`/`--remove` errors with the flag name, as `propose` wraps `--ticket`.
- Phase 2's `check` warning can extend `Meta.TicketProblems` or add a second method that takes the configured systems;
  `TicketProblems` currently reports only malformed entries.

### Task 2

- Phase 2 can replace the no-flag branch in `ticketCmd` (`internal/cli/change_cmds.go`) with fetching and keep the
  `--add`/`--remove` path unchanged.
- `check` should keep using `Meta.TicketProblems`; the system warning can be added there or beside it.
- The `ticket` command already validates the whole list, so Phase 2's fetch can assume canonical, de-duplicated entries
  for any edit it makes. Raw hand-edited front matter can still be malformed until `check` or an edit runs.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `internal/change/change_test.go`
- `internal/change/proposal.go`
- `internal/change/ticket.go`
- `internal/change/ticket_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/templates/files/proposal.md`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 4.5s, test 44s, docs 0s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
