# Task 2 note

## Done

- Narrowed the `design` skill's doc rule: schedule a doc edit only when the change alters something a person or planner
  reads, and never for a generated doc or region, a local why, or a list kept in sync by hand.
- Removed the `ARCHITECTURE.md`/`GLOSSARY.md` read, the `docs for` step, the phase-end `docs impact` sweep, and the doc
  lines from the handoff **Done** section in the `implement` skill. It now says to work from the design and the code and
  edit only the docs a task names.
- Added a Docs section to `docs/concepts/implement-sessions.md` and changed the living-docs session bullet to the close
  step's one `docs impact` pass.
- Ran `good-vibes update`, which refreshed the repo's `gv-design` and `gv-implement` skills.

## Deviations

- The design named only `docs/concepts/implement-sessions.md`, but the removed session sweep was described in the
  living-docs **Doc impact** section. Updated that section's session bullet so it does not stay stale.
- The close pass itself is Task 3's work. The new wording names it ahead of that task, so the close skill and
  `docs/concepts/change-lifecycle.md` must catch up next.

## Open issues

- Task 3 must add the docs pass to the `close` skill and update `docs/concepts/change-lifecycle.md`, whose Step 4 still
  says manual runs update the docs each phase invalidates.
- The living-docs **Stay true** row still credits the final reviewer with judging docs; Phase 3 replaces it.

## Next-phase notes

- `docs/concepts/living-docs.md` is 276 lines and close to its concept budget, so trim elsewhere before adding prose.
- After editing a skill template, rerun `good-vibes update` so `.agents/skills/` matches.

## Commit

docs(skills): move doc upkeep off workers

Workers were told to read high-level docs and sweep the doc impact list after every task, even though the design already
carries what they need. Narrowing the design rule and the implement flow leaves doc upkeep to the planner and one close
pass, and limits worker edits to the docs a task names.
