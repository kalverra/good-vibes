# Task 2: Edit a change's ticket list

## Done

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

- The design did not say what a remove of an absent reference does. The command errors with
  `--remove: ticket <ref> is not linked` instead of silently doing nothing or rewriting a typo into the list.
- The design did not say what `good-vibes ticket <slug>` does before Phase 2 adds fetching. It prints the stored
  references, one per line, and prints nothing when there are none. Phase 2 replaces this branch with fetched context.

## Open issues

- No fetcher exists yet, so `ticket <slug>` does not run a command and its exit code is always 0 only because every path
  succeeds. Phase 2 adds the fetch-failure rule.
- The command edits the proposal in the main changes tree. It has no guard for an unfinished run worktree, the way
  `design` has, so a ticket edit during a run lands on main rather than in the run's copy.
- `status --json` and the Herdr feed still do not carry tickets.

## Next-phase notes

- Phase 2 can replace the no-flag branch in `ticketCmd` (`internal/cli/change_cmds.go`) with fetching and keep the
  `--add`/`--remove` path unchanged.
- `check` should keep using `Meta.TicketProblems`; the system warning can be added there or beside it.
- The `ticket` command already validates the whole list, so Phase 2's fetch can assume canonical, de-duplicated entries
  for any edit it makes. Raw hand-edited front matter can still be malformed until `check` or an edit runs.
