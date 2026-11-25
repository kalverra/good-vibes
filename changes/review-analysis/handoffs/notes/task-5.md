## Done

- Added the embedded `gv-analyze` skill at `internal/templates/files/skills/analyze/SKILL.md`. It reads the digest,
  renames clusters, chooses a guard per theme, applies the lens suggestion rules, weighs fired levers, and writes the
  report to `.good-vibes/analysis/<timestamp>.md`.
- `init` and `update` write the skill through the existing embedded-skill walk, and `good-vibes guide analyze` prints it
  with no registry change.
- Added `TestAnalyzeSkillRules` and an init assertion for the new skill, and raised the expected embedded skill count to
  eight.

## Deviations

None.

## Open issues

- The design's skill check that a thin-history repo produces a "too thin" report is an agent behavior, not a unit test.
  Only the skill text and report path are asserted here.
- Task 6 still owns every living doc: the command reference, the report guide, the orchestrated-runs note, the
  README/AGENTS skill list, and the **Digest** glossary entry. No `docs/` file changed in this task.

## Next-phase notes

- The skill uses the digest field names exactly as `analyze --json` emits them, including `coverage`, `inventory`,
  `thresholds.lens_guidance_short_bytes`, `repeated_next_round`, and lever ids such as `defer-check:test`.
- The report timestamp uses UTC `YYYYMMDD-HHMMSS` so it sorts beside run folder ids.
- Update `TestAnalyzeSkillRules` if the report template or the required rules change in a later task.

## Commit

Add the gv-analyze skill

The analyze command now has an embedded skill that turns its digest into a review report. It keeps the agent on the
digest's ids and guard inventory instead of reading run folders, and it constrains lens advice to cross-change themes.
