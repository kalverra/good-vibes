---
slug: concise-docs
run: 20261119-163746-concise-docs
outcome: done
generated: 2026-11-19T17:00:47Z
---

# Run summary: concise-docs

## Outcome

- Status: done
- Branch: concise-docs
- Close-out: written
- Final verdict: agy@gemini-4-neon-high approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 16m19s
- Cost: $—
- Fresh input tokens: 396607
- Cache read tokens: 2134363
- Cache write tokens: 0
- Output tokens: 19250

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 2550220 | $— |

## Phases

### Phase 1: Add coverage-overlap and root-doc signals to `docs lint`

Tasks:

- [x] Add `covers_overlap`, `root_docs`, and `root_doc_ignore` to `config.LintConfig` in `internal/config/config.go` and `internal/config/defaults.toml` (including `docgen:keys` rows and severity validation), and implement `lintCoversOverlap` (`internal/docs/overlap.go`) and `lintRootDocs` (`internal/docs/rootdocs.go`) wired into `Scan.Lint` in `internal/docs/lint.go`, with unit tests covering same-type overlap, linked vs. unlinked cross-type overlap, standard root meta-files, high-level docs, ignore globs, and severity levels.
- [x] Docs: regenerate `docs/reference/config.md` via `good-vibes docs generate`, document `covers-overlap` and `root-doc` in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`, and add explicit `related` links on any intentional overlapping pairs in this repo so `good-vibes docs lint --all` has no new warnings.

Phase totals: 2 checkpoints, 7m24s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `covers_overlap`, `root_docs`, and `root_doc_ignore` to `config.LintConfig` in `internal/config/config.go` and `internal/config/defaults.toml` (including `docgen:keys` rows and severity validation), and implement `lintCoversOverlap` (`internal/docs/overlap.go`) and `lintRootDocs` (`internal/docs/rootdocs.go`) wired into `Scan.Lint` in `internal/docs/lint.go`, with unit tests covering same-type overlap, linked vs. unlinked cross-type overlap, standard root meta-files, high-level docs, ignore globs, and severity levels.

- Added `CoversOverlap`, `RootDocs`, and `RootDocIgnore` to `config.LintConfig` in `internal/config/config.go`, with severity validation for `docs.lint.covers_overlap` and `docs.lint.root_docs` and doublestar glob validation for `docs.lint.root_doc_ignore`.
- Added default values (`covers_overlap = "warn"`, `root_docs = "warn"`, `root_doc_ignore = []`) under `[docs.lint]` in `internal/config/defaults.toml`, regenerated `docs/reference/config.md` (`config-keys`), and added config validation tests in `internal/config/config_test.go`.
- Implemented `lintCoversOverlap` in `internal/docs/overlap.go` and `lintRootDocs` in `internal/docs/rootdocs.go`, wired both into `Scan.Lint` in `internal/docs/lint.go`, and added unit tests in `internal/docs/overlap_test.go` and `internal/docs/rootdocs_test.go`.

### Task 2: Docs: regenerate `docs/reference/config.md` via `good-vibes docs generate`, document `covers-overlap` and `root-doc` in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`, and add explicit `related` links on any intentional overlapping pairs in this repo so `good-vibes docs lint --all` has no new warnings.

- Verified `docs/reference/config.md` is up to date via `good-vibes docs generate` (`docs generate --check` and `docs generate` both report `ok`).
- Documented `covers-overlap` and `root-doc` rules, exempt meta-files, and `docs.lint.covers_overlap` / `docs.lint.root_docs` / `docs.lint.root_doc_ignore` config keys in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`.
- Added explicit `related` links on the three intentional cross-type overlapping pairs (`docs/reference/doc-front-matter.md` -> `living-docs`, `docs/guides/git-hooks.md` -> `change-lifecycle`, `docs/guides/herdr.md` -> `implement-sessions`), reducing `good-vibes docs lint --all` from 5 warnings to 2 pre-existing same-type warnings (`0 error(s)`).

### Phase 2: Teach conciseness, doc-vs-comment split, and doc pruning in prompts and skills

Tasks:

- [x] Update `internal/orchestrate/prompts/final-reviewer.md` so final reviewers flag cross-doc duplication, local code-retelling in `docs/`, and internal helper names in `GLOSSARY.md` as `[Docs]` findings, and update `internal/orchestrate/prompt_templates_test.go` to verify the rendered prompt.
- [x] Update `internal/templates/files/skills/docs/SKILL.md` (and `.agents/skills/gv-docs/SKILL.md`) with the one-home-per-fact rule, the three-way code-comment vs. living-doc vs. ADR table, and glossary scope guidance; add `internal/templates/files/skills/docs-prune/SKILL.md` (and `.agents/skills/gv-docs-prune/SKILL.md`); and verify discovery and rendering in `internal/templates/templates_test.go`.
- [x] Docs: update `docs/concepts/living-docs.md` with the doc-vs-comment boundary and `gv-docs-prune`, and update `docs/guides/agent-access.md` if it enumerates embedded skills.

Phase totals: 4 checkpoints, 8m14s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: final-reviewer template wiring (`.DocsMap`, `.TouchedDocs`, `.ImpactDocs`, `## Docs checked`, and gate flow) is unchanged; `final-reviewer.md` only adds three `[Docs]` finding bullets inside the existing `## Docs` block. (agy@gemini-4-neon-high)
- docs/reference/commands.md — updated
