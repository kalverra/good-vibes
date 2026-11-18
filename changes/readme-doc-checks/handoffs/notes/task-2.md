## Done

- Updated `internal/templates/files/agents.md` and `AGENTS.md` to include `README.md` (`amends: [readme]`) alongside `ARCHITECTURE.md` and `GLOSSARY.md` and state the Diátaxis front-door and inverted-pyramid rules.
- Updated `propose`, `implement`, and `docs` skill templates (`internal/templates/files/skills/*/SKILL.md` and `.agents/skills/gv-*/SKILL.md`) with the `readme` high-level guard, `amends: [readme]` criteria, and Diátaxis front-door and inverted-pyramid rules.
- Regenerated golden files under `internal/templates/testdata/golden/` (`agents.md` and `skills/{propose,implement,docs}/SKILL.md`).
- Added `TestReadmeGuidanceInAgentsAndSkills` in `internal/templates/templates_test.go` and updated `TestInitCreatesProject` in `internal/cli/cli_test.go`.

## Deviations

- Also updated `TestInitCreatesProject` in `internal/cli/cli_test.go` to match the updated high-level doc list (`README.md`, `ARCHITECTURE.md`, and `GLOSSARY.md`) in the generated `AGENTS.md` block.

## Open issues

None.

## Next-phase notes

- Templates, `.agents/skills/gv-*`, `AGENTS.md`, and golden files now reflect the `readme` guard and README rules; the next task can update `GLOSSARY.md`, living docs under `docs/`, and `README.md`.
