# Phase 3: Phase 3: Teach the skills

## Done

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

## Deviations

### Task 5

- None.

## Open issues

### Task 5

- `internal/templates/files/skills/propose/SKILL.md` still lacks the `depends_on` paragraph that
  `.agents/skills/propose/SKILL.md` has. That drift predates this task; adding only the ticket step keeps it unchanged.
- The guide names `twg` but does not cover installing it or its auth. It stays a single example; another tracker CLI
  needs its own argv.
- `status --json` and the Herdr feed still do not carry tickets or URLs, as task 4 recorded.

## Next-phase notes

### Task 5

- Phase 3 ends here. The close-out can point at `docs/guides/tickets.md` and the two skill steps as the user-facing
  result.
- Keep `docs/reference/config.md` as the source of truth for the config keys; the guide shows only the common shape.

## Files touched

- `.agents/skills/design/SKILL.md`
- `.agents/skills/propose/SKILL.md`
- `docs/guides/tickets.md`
- `docs/llms.txt`
- `docs/reference/config.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/testdata/golden/skills/design/SKILL.md`
- `internal/templates/testdata/golden/skills/propose/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: test 46.3s, docs 200ms; skipped: lint (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
