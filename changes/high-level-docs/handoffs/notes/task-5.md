# Task 5

## Done

- The `propose` skill now reads `ARCHITECTURE.md` and `GLOSSARY.md` first, passes `--amends` only when a change edits a
  guarded doc, explains the amendment in the Decision, and states the `architecture` and `glossary` thresholds.
- The `design` skill reads both docs first, uses glossary terms exactly, and tells the TODO to name a task for each
  amended high-level doc.
- The `implement` and `docs` skills add a glossary term as the work coins it, refuse to reword an existing term without
  an amending change, and keep the architecture doc in step with a moved boundary or invariant.
- Updated the four skills under `internal/templates/files/skills`, their golden copies, and this repo's
  `.agents/skills` copies.

## Deviations

- None.

## Open issues

- The `propose` skill still differs between the two copies: `.agents/skills/propose/SKILL.md` carries the `depends_on`
  guidance the template lacks. That drift predates this change and is documented in `docs/decisions/effort-criteria.md`;
  I added the new `amends` text to both and left the drift alone.

## Next-phase notes

- The next task writes this repo's `ARCHITECTURE.md` and `GLOSSARY.md`. Follow the skill text from this task: each
  architecture section leads with a diagram, and each glossary term is a `##` heading with a definition.
- `.agents/skills` is a copy of the embedded templates written by `init`; keep the two in step when editing a skill.
