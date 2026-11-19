# Task 4

## Done

- Updated `internal/templates/files/skills/docs/SKILL.md` and `.agents/skills/gv-docs/SKILL.md` with Principle 6 (`One home per fact`), the `Docs vs. code comments` three-way split table (`Code comment`, `Living doc`, `ADR`), and tightened `GLOSSARY.md` scope guidance (domain terms shared across code and docs, not internal helper or struct names).
- Added `internal/templates/files/skills/docs-prune/SKILL.md` and `.agents/skills/gv-docs-prune/SKILL.md` describing the whole-tree audit workflow (`good-vibes docs lint --all`, `covers-overlap`, `root-doc`, `budget` overrides, moving local invariants to code comments, and high-level doc guards).
- Fixed `templates.SkillNames()` in `internal/templates/templates.go` to call `slices.Sort(names)` so `docs` and `docs-prune` sort lexicographically rather than by `"skills/<name>/SKILL.md"` path order (`'-'` before `'/'`).
- Added `TestDocsAndDocsPruneSkills` in `internal/templates/templates_test.go` and updated the embedded skill count in `internal/cli/skills_test.go` (`TestSkillsInstallWritesStubs`) from 6 to 7.

## Deviations

- Updated `internal/templates/templates.go` (`SkillNames`) to sort skill names explicitly after `TestSkillNames` caught that `"skills/docs-prune/SKILL.md"` sorted before `"skills/docs/SKILL.md"`.
- Updated `internal/cli/skills_test.go` (`require.Len(t, templates.SkillNames(), 7)`) to reflect the added `docs-prune` skill.

## Open issues

- None.

## Next-phase notes

- None.
