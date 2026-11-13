# Phase 2: Phase 2: Fetch ticket context

## Done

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

## Deviations

### Task 3

- The design only said `url` is optional and `{key}` is replaced. Validation now also requires an http(s) scheme and a
  `{key}` placeholder when `url` is set, and requires `{key}` somewhere in a non-empty `fetch`. Without those, a typo
  would silently produce a static URL or run a command that never sees the ticket key.
- The design showed `Fetcher` with only a `Systems` field and said tests inject the process runner. The runner is an
  unexported `run Runner` field, and the package tests live in `package ticket` to set it. No caller needs to inject a
  runner outside tests.
- `applyTicketDefaults` uses a value receiver so `Config` keeps one receiver style. It still writes into the map, which
  a value receiver may do.

### Task 4

- The task named only the `ticket` command and `check`. Task 3's next-phase notes handed the `status` URL to this task,
  and the design's Approach and Verification both require `status` to show the link, so it now prints
  `ticket: <ref> (<url>)`. It still does not fetch.
- The design did not say what `ticket` does with a malformed reference. It prints a `## <trimmed entry>` block with the
  parse error as `fetch failed: <reason>` and exits 0, so a hand-edited bad line neither hides the good tickets nor
  stops a skill.
- `check` warns once per system rather than once per ticket. Two tickets in the same unconfigured system have the same
  problem, so the second warning adds noise.

## Open issues

### Task 3

- Nothing calls the fetcher yet. `good-vibes ticket <slug>` still prints the stored references one per line, and
  `status` does not print URLs. Both belong to the task that wires the command.
- `check` does not warn about a system with no `fetch` yet. The config validation accepts that shape on purpose so the
  warning can be added without failing the load.
- A `fetch` command runs in the process working directory, because the table has no `dir` key. That is fine for a CLI
  such as `twg`, but a fetcher that needs the project root cannot ask for it yet.

### Task 4

- The skills still do not run `good-vibes ticket <slug>` before writing. That is Phase 3.
- The CLI fetch test uses `echo`, so it covers success, an unknown system, exit 0, and the status URL, but not a timeout
  or oversized output at the command layer. `internal/ticket` tests cover those paths.
- A `fetch` command still runs in the process working directory, because the table has no `dir` key. Task 3 recorded
  this; nothing here changes it.

## Next-phase notes

### Task 3

- Replace the no-flag branch in `ticketCmd` (`internal/cli/change_cmds.go`) with `ticket.Fetcher{Systems:
  loaded.Config.Tickets}.Fetch(ctx, refs)`. Parse `proposal.Meta.Tickets` with `change.ParseTicketRef`; the fetcher
  takes `[]change.TicketRef`.
- The fetcher returns results in input order, so the command can print them directly. Print `Result.URL` when set,
  `Result.Text` when the fetch succeeded, and `fetch failed: <err>` otherwise. Keep exit code 0 on a failed fetch.
- For `check`, compare each ref's system against `cfg.Tickets` and warn when the system is missing or its `Fetch` is
  empty. `Meta.TicketProblems` still reports malformed refs as errors.
- For `status`, substitute `{key}` in `TicketSystem.URL` with `strings.ReplaceAll(..., config.TicketKeyPlaceholder,
  ref.Key)`; do not fetch.

### Task 4

- Phase 3: the `propose` and `design` skills should run `good-vibes ticket <slug>` before writing and treat the output
  as context only. The command's first line already says it is external data; the skills should repeat the rule.
- The fetcher guide should show the same `[tickets.<system>]` shape as `docs/reference/config.md`, mention a read-only
  command, and point at `check`'s warning as the way to find a link with no fetch.
- `status --json` and the Herdr feed still do not carry tickets or URLs. Nothing in this phase asked for it.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/ticket/ticket.go`
- `internal/ticket/ticket_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 7.1s, test 51.1s, docs 900ms; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
