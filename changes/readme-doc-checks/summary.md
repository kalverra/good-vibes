---
slug: readme-doc-checks
run: 20261118-145100-readme-doc-checks
outcome: done
generated: 2026-11-18T15:11:22Z
---

# Run summary: readme-doc-checks

## Outcome

- Status: done
- Branch: readme-doc-checks
- Close-out: drafted
- Final verdict: agy@gemini-4-argon-high approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 1
- Checkpoints: 4
- Duration: 13m50s
- Cost: $—
- Fresh input tokens: 567260
- Cache read tokens: 3520752
- Cache write tokens: 0
- Output tokens: 54228

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 4142240 | $— |

## Phases

### Phase 1: Scan, guard, and check README.md as a front-matter-free high-level doc

Tasks:

- [x] Add `NoFrontMatter` and `LoadHighLevel` in `internal/docs/doc.go`, wire `Tree.scanHighLevel` in `internal/docs/tree.go` to use it, skip front-matter-only checks and `llms.txt`/`docs list` entries when `NoFrontMatter` is true in `internal/docs/lint.go`, `internal/docs/index.go`, and `internal/cli/docs_cmds.go`, add `[docs.high_level.readme]` (`guard = "file"`) to `internal/config/defaults.toml` (and add `readme` to `amends` in `changes/readme-doc-checks/proposal.md`), with unit tests in `internal/config/config_test.go`, `internal/docs/docs_test.go`, and `internal/check/check_test.go`.
- [x] Update `internal/templates/files/agents.md`, `AGENTS.md`, and the `propose`, `implement`, and `docs` skill templates (`internal/templates/files/skills/*/SKILL.md`, `.agents/skills/gv-*/SKILL.md`, and `internal/templates/testdata/golden/`) with the `readme` high-level guard and the Diátaxis front-door and inverted-pyramid rules, with template tests in `internal/templates/templates_test.go`.
- [x] Docs: update `GLOSSARY.md` (`Living docs`), `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`, `docs/reference/change-files.md`, and `docs/reference/config.md` to document `[docs.high_level.readme]`, its file guard, optional high-level front matter, and the README principles.

Phase totals: 4 checkpoints, 13m0s, $—, 3066009 input / 40671 output / 2640564 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `NoFrontMatter` and `LoadHighLevel` in `internal/docs/doc.go`, wire `Tree.scanHighLevel` in `internal/docs/tree.go` to use it, skip front-matter-only checks and `llms.txt`/`docs list` entries when `NoFrontMatter` is true in `internal/docs/lint.go`, `internal/docs/index.go`, and `internal/cli/docs_cmds.go`, add `[docs.high_level.readme]` (`guard = "file"`) to `internal/config/defaults.toml` (and add `readme` to `amends` in `changes/readme-doc-checks/proposal.md`), with unit tests in `internal/config/config_test.go`, `internal/docs/docs_test.go`, and `internal/check/check_test.go`.

- Added `Doc.NoFrontMatter` and `LoadHighLevel(path, docType)` in `internal/docs/doc.go`, and wired `Tree.scanHighLevel` in `internal/docs/tree.go` to load high-level docs with optional YAML front matter.
- Updated `lintDoc` (`internal/docs/lint.go`), `Scan.highLevelDocs` (`internal/docs/index.go`), and `docsListCmd` (`internal/cli/docs_cmds.go`) to skip front-matter-only checks and `llms.txt` / `docs list` entries when `NoFrontMatter` is true.
- Added `[docs.high_level.readme]` (`path = "README.md"`, `guard = "file"`, empty template/sections) to `internal/config/defaults.toml` and added `readme` to `amends` in `changes/readme-doc-checks/proposal.md`.
- Added unit tests in `internal/config/config_test.go`, `internal/docs/docs_test.go`, and `internal/check/check_test.go`.

### Task 2: Update `internal/templates/files/agents.md`, `AGENTS.md`, and the `propose`, `implement`, and `docs` skill templates (`internal/templates/files/skills/*/SKILL.md`, `.agents/skills/gv-*/SKILL.md`, and `internal/templates/testdata/golden/`) with the `readme` high-level guard and the Diátaxis front-door and inverted-pyramid rules, with template tests in `internal/templates/templates_test.go`.

- Updated `internal/templates/files/agents.md` and `AGENTS.md` to include `README.md` (`amends: [readme]`) alongside `ARCHITECTURE.md` and `GLOSSARY.md` and state the Diátaxis front-door and inverted-pyramid rules.
- Updated `propose`, `implement`, and `docs` skill templates (`internal/templates/files/skills/*/SKILL.md` and `.agents/skills/gv-*/SKILL.md`) with the `readme` high-level guard, `amends: [readme]` criteria, and Diátaxis front-door and inverted-pyramid rules.
- Regenerated golden files under `internal/templates/testdata/golden/` (`agents.md` and `skills/{propose,implement,docs}/SKILL.md`).
- Added `TestReadmeGuidanceInAgentsAndSkills` in `internal/templates/templates_test.go` and updated `TestInitCreatesProject` in `internal/cli/cli_test.go`.

### Task 3: Docs: update `GLOSSARY.md` (`Living docs`), `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`, `docs/reference/change-files.md`, and `docs/reference/config.md` to document `[docs.high_level.readme]`, its file guard, optional high-level front matter, and the README principles.

- Updated `Living docs` in `GLOSSARY.md` to include `README.md` alongside `ARCHITECTURE.md` and `GLOSSARY.md`.
- Updated `docs/concepts/living-docs.md` to document `README.md` as a guarded high-level doc (`guard = "file"`, no `template`, optional YAML front matter, Diátaxis front door and inverted-pyramid rules) and clarify that front-matter-free high-level docs skip front-matter checks and `llms.txt` / `docs list`.
- Updated `docs/reference/doc-front-matter.md` (`High-level docs`) to document `README.md`, optional YAML front matter on high-level docs, which lint/index rules are skipped vs. run when front matter is omitted, and the README principles.
- Updated `docs/reference/change-files.md` (`amends`) to include `readme` in the default `[docs.high_level.<name>]` list (`guard = "file"`).
- Updated `docs/reference/config.md` (`High-level docs`) to document `[docs.high_level.readme]`, empty `template` skipping `init`, and optional YAML front matter on high-level docs.

## Final gate

- Rounds used: 0; verify failures: 1
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/change-lifecycle.md — still true: describes `amends` as declaring the high-level docs an accepted change may edit and defers the default high-level doc list to `docs/reference/change-files.md`. (agy@gemini-4-argon-high)
- docs/guides/agent-access.md — still true: covers how `good-vibes guide` and `good-vibes skills install` deliver the embedded `AGENTS.md` and `gv-*` skill templates without hardcoding the high-level doc names. (agy@gemini-4-argon-high)
- docs/guides/git-hooks.md — still true: describes hook snippets and `check --fast` versus full `check` behavior, which continues to run high-level guards and doc lint on commit. (agy@gemini-4-argon-high)
- docs/reference/commands.md — still true: documents `init` writing missing high-level docs from their `template` (`ARCHITECTURE.md` and `GLOSSARY.md` by default since `readme` has an empty `template`), `check` enforcing `high-level` guards, and `docs list` printing docs with `id`, `path`, and `summary`. (agy@gemini-4-argon-high)
