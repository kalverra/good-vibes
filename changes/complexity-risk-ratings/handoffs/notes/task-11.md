## Done

- Updated `internal/templates/files/proposal.md` to replace `# effort: easy | medium | hard` with `# complexity: low | medium | high` and `# risk: low | medium | high`, and updated the `## Decision` prompt comment to explain both axes.
- Updated `internal/templates/files/design.md` to instruct authors to rate each phase with `Complexity:` and `Risk:` under its heading rather than at the design level.
- Updated both embedded and installed propose skills (`internal/templates/files/skills/propose/SKILL.md` and `.agents/skills/gv-propose/SKILL.md`) with `complexity` and `risk` rubrics anchored in agent failure modes and automated verification coverage.
- Updated both embedded and installed design skills (`internal/templates/files/skills/design/SKILL.md` and `.agents/skills/gv-design/SKILL.md`) with per-phase `Complexity:` and `Risk:` rubrics and explicit guidance against design-level ratings.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 12 can update `docs/`, `README.md`, and `docs/llms.txt` to replace the remaining `effort` references with `complexity` and `risk`.

## Commit

Update proposal/design templates and skills for complexity and risk

Replace legacy `effort` guidance in proposal and design templates and in both embedded and installed `gv-propose`/`gv-design` skills with orthogonal `complexity` and `risk` rubrics anchored in agent failure modes and automated verification coverage.
