# Task 8

## Done

- Both copies of the `close` skill (`.agents/skills/close/SKILL.md` and
  `internal/templates/files/skills/close/SKILL.md`) now say that `done` carries the run summary's `## Docs checked`
  section into the ADR, and that the close-out mentions a doc only when a judgment needs explaining.
- The wording matches the close step in `docs/concepts/change-lifecycle.md`, which task 7 already updated.
- `internal/templates/testdata/golden/skills/close/SKILL.md` was refreshed from the template; the golden test passes and
  no other golden file changed.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 6 adds `covers` to this repo's docs. Any doc added there will appear in later runs' impact lists and summary
  sections with no further code change, and its verdicts will land in the ADR through the section this task documents.
- The skill files are plain Markdown copies, not generated at runtime. A later edit to the close template must also
  update `.agents/skills/close/SKILL.md` and the golden file in the same change.
