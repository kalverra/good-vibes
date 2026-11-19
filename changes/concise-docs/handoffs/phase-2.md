# Phase 2: Phase 2: Teach conciseness, doc-vs-comment split, and doc pruning in prompts and skills

## Done

### Task 3: Update `internal/orchestrate/prompts/final-reviewer.md` so final reviewers flag cross-doc duplication, local code-retelling in `docs/`, and internal helper names in `GLOSSARY.md` as `[Docs]` findings, and update `internal/orchestrate/prompt_templates_test.go` to verify the rendered prompt.

- Updated `internal/orchestrate/prompts/final-reviewer.md` under `## Docs` to instruct final reviewers to flag cross-doc duplication, local code-retelling in `docs/`, and internal helper or struct names in `GLOSSARY.md` as `[Docs]` findings.
- Updated `TestDefaultFinalReviewerTemplateDocsSection` in `internal/orchestrate/prompt_templates_test.go` to verify the new `[Docs]` checks render when `DocsMap` is present and are omitted when `DocsMap` is empty.
- Verified with `go test -v -run TestDefaultFinalReviewer ./internal/orchestrate/` (pass) and `golangci-lint run ./internal/orchestrate/...` (0 issues).

### Task 4: Update `internal/templates/files/skills/docs/SKILL.md` (and `.agents/skills/gv-docs/SKILL.md`) with the one-home-per-fact rule, the three-way code-comment vs. living-doc vs. ADR table, and glossary scope guidance; add `internal/templates/files/skills/docs-prune/SKILL.md` (and `.agents/skills/gv-docs-prune/SKILL.md`); and verify discovery and rendering in `internal/templates/templates_test.go`.

- Updated `internal/templates/files/skills/docs/SKILL.md` and `.agents/skills/gv-docs/SKILL.md` with Principle 6 (`One home per fact`), the `Docs vs. code comments` three-way split table (`Code comment`, `Living doc`, `ADR`), and tightened `GLOSSARY.md` scope guidance (domain terms shared across code and docs, not internal helper or struct names).
- Added `internal/templates/files/skills/docs-prune/SKILL.md` and `.agents/skills/gv-docs-prune/SKILL.md` describing the whole-tree audit workflow (`good-vibes docs lint --all`, `covers-overlap`, `root-doc`, `budget` overrides, moving local invariants to code comments, and high-level doc guards).
- Fixed `templates.SkillNames()` in `internal/templates/templates.go` to call `slices.Sort(names)` so `docs` and `docs-prune` sort lexicographically rather than by `"skills/<name>/SKILL.md"` path order (`'-'` before `'/'`).
- Added `TestDocsAndDocsPruneSkills` in `internal/templates/templates_test.go` and updated the embedded skill count in `internal/cli/skills_test.go` (`TestSkillsInstallWritesStubs`) from 6 to 7.

### Task 5: Docs: update `docs/concepts/living-docs.md` with the doc-vs-comment boundary and `gv-docs-prune`, and update `docs/guides/agent-access.md` if it enumerates embedded skills.

- Updated `docs/concepts/living-docs.md` (`## Principles`) to include the sixth principle (`One home per fact` with `covers-overlap`), added `## Docs vs. code comments` with the three-way `Code comment` / `Living doc` / `ADR` boundary table and ADR-pointer guidance, and added `## Pruning` documenting `gv-docs-prune` and high-level doc guards.
- Updated `docs/guides/agent-access.md` (`## The guide` and `## Install the stubs`) to include `docs-prune` / `gv-docs-prune` alongside `configure`.
- Verified with `go run ./cmd/good-vibes docs lint` (0 errors; only the 2 pre-existing `covers-overlap` warnings on untouched docs).

## Deviations

### Task 4

- Updated `internal/templates/templates.go` (`SkillNames`) to sort skill names explicitly after `TestSkillNames` caught that `"skills/docs-prune/SKILL.md"` sorted before `"skills/docs/SKILL.md"`.
- Updated `internal/cli/skills_test.go` (`require.Len(t, templates.SkillNames(), 7)`) to reflect the added `docs-prune` skill.

## Open issues

### Task 4

- None.

## Next-phase notes

### Task 4

- None.

## Files touched

- `.agents/skills/gv-docs-prune/SKILL.md`
- `.agents/skills/gv-docs/SKILL.md`
- `docs/concepts/living-docs.md`
- `docs/guides/agent-access.md`
- `internal/cli/skills_test.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/templates/files/skills/docs-prune/SKILL.md`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/templates.go`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: docs 1.3s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
