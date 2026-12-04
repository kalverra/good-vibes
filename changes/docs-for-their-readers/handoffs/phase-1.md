# Phase 1: Phase 1: Say who docs are for

## Done

### Task 1: Add the Readers rule to the shipped text: the `agents.md` template's Rules (which also feeds the `guide` overview), and the `docs`, `propose`, and `design` skill templates, naming each doc type's readers in the `docs` skill. Add a Readers section to `docs/concepts/living-docs.md`, the **Planner** term to `GLOSSARY.md`, and one line to the README's Document section. Run `good-vibes update` to refresh this repo's `AGENTS.md` block and `.agents/skills/`.

- Replaced the unscoped `docs for` rule in `agents.md` with a Readers line: docs are for people and planners, and a
  planner distills what a worker needs into the design.
- Added a Readers section and per-type readers to the `docs` skill, and planner doc-reading guidance to the `propose`
  and `design` skills.
- Added a Readers section with the transcript counts to `docs/concepts/living-docs.md`, a **Planner** term to
  `GLOSSARY.md`, and one readers line to the README's Document section.
- Ran `good-vibes update`, which refreshed the repo's `AGENTS.md` block and the `gv-docs`, `gv-propose`, and
  `gv-design` skills.

## Deviations

None.

## Open issues

### Task 1

- `docs/concepts/living-docs.md` sits exactly at its 250-line concept budget, so later phase edits must trim prose
  elsewhere before adding more.
- The living-docs Doc impact section, the `implement` skill, and the `docs` skill's Stay true principle still describe
  the per-task impact sweep and the final reviewer as the doc judge. Phases 2 and 3 replace those.

## Next-phase notes

### Task 1

- Phase 2 must narrow the `design` skill's doc rule, drop the doc reads and impact sweep from `implement`, add the
  session docs pass to `close`, and update `docs/concepts/implement-sessions.md` and
  `docs/concepts/change-lifecycle.md`.
- After editing any skill template, rerun `good-vibes update` so the repo copies under `.agents/skills/` stay in step.

## Files touched

- `.agents/skills/gv-design/SKILL.md`
- `.agents/skills/gv-docs/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `AGENTS.md`
- `GLOSSARY.md`
- `README.md`
- `docs/concepts/living-docs.md`
- `docs/decisions/agents/skill-drift-check.md`
- `internal/templates/files/agents.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 600ms, markdown changed: docs/decisions/agents/skill-drift-check.md, docs 200ms; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
