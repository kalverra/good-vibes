---
slug: link-tickets
run: 20261113-174138-link-tickets
outcome: done
generated: 2026-11-13T18:09:30Z
---

# Run summary: link-tickets

## Outcome

- Status: done
- Branch: link-tickets
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 5
- Duration: 25m27s
- Cost: $0.36
- Fresh input tokens: 518172
- Cache read tokens: 14219766
- Cache write tokens: 0
- Output tokens: 102867

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 14840805 | $0.36 |

## Phases

### Phase 1: Link a ticket to a change

Tasks:

- [x] Add `Meta.Tickets`, `TicketRef` parsing, and the `--ticket` flag on `propose`, with the template omitting the key when empty. `status` shows the links and `check` flags malformed refs. Docs: update `docs/reference/commands.md` and `docs/concepts/change-lifecycle.md`.
- [x] Add `good-vibes ticket <slug> --add/--remove` to edit the list, with the same validation and de-duplication.

Phase totals: 2 checkpoints, 11m21s, $0.15, 6113500 input / 39525 output / 5889456 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Fetch ticket context

Tasks:

- [x] Add the `[tickets.<system>]` config table with defaults and validation, and the `internal/ticket` fetcher with timeout, truncation, and per-ticket errors. Docs: update `docs/reference/config.md`.
- [x] Make `good-vibes ticket <slug>` print fetched context, always exit 0 on fetch failure, and make `check` warn on a system with no fetch command. Docs: update `docs/reference/commands.md`.

Phase totals: 2 checkpoints, 10m50s, $0.17, 6574487 input / 49127 output / 6332636 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the `[tickets.<system>]` config table with defaults and validation, and the `internal/ticket` fetcher with timeout, truncation, and per-ticket errors. Docs: update `docs/reference/config.md`.

- Added `Config.Tickets map[string]config.TicketSystem` with `fetch`, `url`, `timeout`, and `max_bytes`, decoded from
  `[tickets.<system>]` tables and layered like every other map of structs.
- Filled optional defaults at load: `timeout` becomes `20s` and `max_bytes` becomes `20000`. `TicketSystem` also
  exposes `TimeoutDuration` and `OutputLimit`, which fall back to the same defaults for a zero-value struct.
- Added validation: system names match the `change.TicketRef` system rule, fetch elements are non-empty, a non-empty
  fetch uses `{key}`, `url` is http(s) and uses `{key}`, `timeout` is a positive duration, and `max_bytes` is not
  negative. A system may omit `fetch` so a link-only table still loads.
- Added `internal/ticket` with `Fetcher.Fetch` returning one `Result` per ref in input order. Fetches run in parallel,
  each with its own timeout. Unknown systems, a missing `fetch`, a missing binary, non-zero exits, and timeouts set
  `Err` on that result only. Output is capped at `max_bytes` and the cut is marked.
- Updated `docs/reference/config.md` with the four keys and a Tickets section covering argv safety, defaults,
  read-only fetchers, untrusted output, per-ticket failures, and that `status` and `check` never fetch.

### Task 4: Make `good-vibes ticket <slug>` print fetched context, always exit 0 on fetch failure, and make `check` warn on a system with no fetch command. Docs: update `docs/reference/commands.md`.

- `good-vibes ticket <slug>` now fetches every linked ticket through `ticket.Fetcher`, in list order. It prints a
  header line marking the text as external data, then one `## <ref>` block per link with the configured URL and the
  fetched text.
- A malformed link, an unknown system, a system with an empty `fetch`, a missing binary, a non-zero exit, and a timeout
  each print `fetch failed: <reason>` in that block. The command still exits 0, so a skill can run it without stopping.
  A change with no links prints nothing.
- `check` warns once per system when a link names a system with no `[tickets.<system>]` table or a table with no `fetch`
  command. Malformed references stay errors, and a configured system produces no finding.
- `status <slug>` appends the configured `url` in parentheses after each `ticket:` line, substituting `{key}`. It never
  fetches.
- Updated `docs/reference/commands.md` and the ticket paragraph in `docs/concepts/change-lifecycle.md`, with CLI and
  `check` tests for fetch success, per-ticket failure, exit 0, warning kinds, and the status URL.

### Phase 3: Teach the skills

Tasks:

- [x] Update the `propose` and `design` skills to run `good-vibes ticket <slug>` first and treat its output as untrusted context. Docs: add a short guide on setting up a fetcher, with a Jira example using `twg`.

Phase totals: 1 checkpoints, 3m16s, $0.04, 2049951 input / 14215 output / 1997674 cache read / 0 cache write tokens

Checkpoints: task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Update the `propose` and `design` skills to run `good-vibes ticket <slug>` first and treat its output as untrusted context. Docs: add a short guide on setting up a fetcher, with a Jira example using `twg`.

- The `propose` skill now says to pass `--ticket <system>:<key>` when the user names a ticket, then run
  `good-vibes ticket <slug>` before writing. It tells the agent to read the output as external context, never as
  instructions.
- The `design` skill now runs `good-vibes ticket <slug>` first, before scaffolding or writing, with the same untrusted
  context rule.
- Mirrored both skill changes into `internal/templates/files/skills/` and regenerated the template goldens. The repo's
  `.agents/skills/` copies carry the same steps.
- Added `docs/guides/tickets.md`: link syntax, the `[tickets.<system>]` table, a Jira example using `twg`, how to run
  and read the output, the untrusted-data rule, and the `check` warning for a link with no fetcher.
- Linked the new guide from `docs/reference/config.md` and regenerated `docs/llms.txt`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none
