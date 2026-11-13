# Task 4 notes

## Done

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

- The task named only the `ticket` command and `check`. Task 3's next-phase notes handed the `status` URL to this task,
  and the design's Approach and Verification both require `status` to show the link, so it now prints
  `ticket: <ref> (<url>)`. It still does not fetch.
- The design did not say what `ticket` does with a malformed reference. It prints a `## <trimmed entry>` block with the
  parse error as `fetch failed: <reason>` and exits 0, so a hand-edited bad line neither hides the good tickets nor
  stops a skill.
- `check` warns once per system rather than once per ticket. Two tickets in the same unconfigured system have the same
  problem, so the second warning adds noise.

## Open issues

- The skills still do not run `good-vibes ticket <slug>` before writing. That is Phase 3.
- The CLI fetch test uses `echo`, so it covers success, an unknown system, exit 0, and the status URL, but not a timeout
  or oversized output at the command layer. `internal/ticket` tests cover those paths.
- A `fetch` command still runs in the process working directory, because the table has no `dir` key. Task 3 recorded
  this; nothing here changes it.

## Next-phase notes

- Phase 3: the `propose` and `design` skills should run `good-vibes ticket <slug>` before writing and treat the output
  as context only. The command's first line already says it is external data; the skills should repeat the rule.
- The fetcher guide should show the same `[tickets.<system>]` shape as `docs/reference/config.md`, mention a read-only
  command, and point at `check`'s warning as the way to find a link with no fetch.
- `status --json` and the Herdr feed still do not carry tickets or URLs. Nothing in this phase asked for it.
