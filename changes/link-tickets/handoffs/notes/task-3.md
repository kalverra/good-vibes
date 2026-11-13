# Task 3 notes

## Done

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

## Deviations

- The design only said `url` is optional and `{key}` is replaced. Validation now also requires an http(s) scheme and a
  `{key}` placeholder when `url` is set, and requires `{key}` somewhere in a non-empty `fetch`. Without those, a typo
  would silently produce a static URL or run a command that never sees the ticket key.
- The design showed `Fetcher` with only a `Systems` field and said tests inject the process runner. The runner is an
  unexported `run Runner` field, and the package tests live in `package ticket` to set it. No caller needs to inject a
  runner outside tests.
- `applyTicketDefaults` uses a value receiver so `Config` keeps one receiver style. It still writes into the map, which
  a value receiver may do.

## Open issues

- Nothing calls the fetcher yet. `good-vibes ticket <slug>` still prints the stored references one per line, and
  `status` does not print URLs. Both belong to the task that wires the command.
- `check` does not warn about a system with no `fetch` yet. The config validation accepts that shape on purpose so the
  warning can be added without failing the load.
- A `fetch` command runs in the process working directory, because the table has no `dir` key. That is fine for a CLI
  such as `twg`, but a fetcher that needs the project root cannot ask for it yet.

## Next-phase notes

- Replace the no-flag branch in `ticketCmd` (`internal/cli/change_cmds.go`) with `ticket.Fetcher{Systems:
  loaded.Config.Tickets}.Fetch(ctx, refs)`. Parse `proposal.Meta.Tickets` with `change.ParseTicketRef`; the fetcher
  takes `[]change.TicketRef`.
- The fetcher returns results in input order, so the command can print them directly. Print `Result.URL` when set,
  `Result.Text` when the fetch succeeded, and `fetch failed: <err>` otherwise. Keep exit code 0 on a failed fetch.
- For `check`, compare each ref's system against `cfg.Tickets` and warn when the system is missing or its `Fetch` is
  empty. `Meta.TicketProblems` still reports malformed refs as errors.
- For `status`, substitute `{key}` in `TicketSystem.URL` with `strings.ReplaceAll(..., config.TicketKeyPlaceholder,
  ref.Key)`; do not fetch.
