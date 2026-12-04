# Task 1 note

## Done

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

- `docs/concepts/living-docs.md` sits exactly at its 250-line concept budget, so later phase edits must trim prose
  elsewhere before adding more.
- The living-docs Doc impact section, the `implement` skill, and the `docs` skill's Stay true principle still describe
  the per-task impact sweep and the final reviewer as the doc judge. Phases 2 and 3 replace those.

## Next-phase notes

- Phase 2 must narrow the `design` skill's doc rule, drop the doc reads and impact sweep from `implement`, add the
  session docs pass to `close`, and update `docs/concepts/implement-sessions.md` and
  `docs/concepts/change-lifecycle.md`.
- After editing any skill template, rerun `good-vibes update` so the repo copies under `.agents/skills/` stay in step.

## Commit

docs: name the readers living docs serve

Living docs had no stated audience, so every worker task paid for doc upkeep and planners got no rule saying what to
read. Naming people and planners as the readers, in the shipped skills and templates, sets up the move to one docs pass
and generated references in every repo.
