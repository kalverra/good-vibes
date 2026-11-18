# Task 5

## Done

- Updated `internal/change/closeout_guide.md`, `internal/templates/files/skills/close/SKILL.md`, and `.agents/skills/gv-close/SKILL.md` so `gv-close` checks and fixes any existing `closeout.md` and runs `good-vibes done <slug>` without `draft: true` or human sign-off.
- Updated step 5 (`Close`) in `internal/templates/files/agents.md` and `AGENTS.md` to drop the `draft: true` and human approval wording.
- Verified `go test -v ./internal/templates/...` passes (`TestCloseSkillHoldsCloseoutGuide`, `TestRootAgentsBlockMatchesTemplate`, `TestTemplatesPassMarkdownLint`, and all template tests).

## Deviations

None.

## Open issues

- Remaining `docs/`, `GLOSSARY.md`, `README.md`, and `internal/change` draft-gate cleanup are still pending in later tasks.

## Next-phase notes

- None.
