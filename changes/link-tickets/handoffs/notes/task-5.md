# Task 5 notes

## Done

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

## Deviations

- None.

## Open issues

- `internal/templates/files/skills/propose/SKILL.md` still lacks the `depends_on` paragraph that
  `.agents/skills/propose/SKILL.md` has. That drift predates this task; adding only the ticket step keeps it unchanged.
- The guide names `twg` but does not cover installing it or its auth. It stays a single example; another tracker CLI
  needs its own argv.
- `status --json` and the Herdr feed still do not carry tickets or URLs, as task 4 recorded.

## Next-phase notes

- Phase 3 ends here. The close-out can point at `docs/guides/tickets.md` and the two skill steps as the user-facing
  result.
- Keep `docs/reference/config.md` as the source of truth for the config keys; the guide shows only the common shape.
