# Phase 1: Phase 1: Scan, guard, and check README.md as a front-matter-free high-level doc

## Done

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

## Deviations

### Task 2

- Also updated `TestInitCreatesProject` in `internal/cli/cli_test.go` to match the updated high-level doc list (`README.md`, `ARCHITECTURE.md`, and `GLOSSARY.md`) in the generated `AGENTS.md` block.

## Open issues

None.

## Next-phase notes

### Task 1

- `[docs.high_level.readme]` is now active by default with `guard = "file"` and `path = "README.md"`, and `changes/readme-doc-checks/proposal.md` lists `readme` in `amends`, so the next phase can update `README.md` and living docs/skills under the new guard.

### Task 2

- Templates, `.agents/skills/gv-*`, `AGENTS.md`, and golden files now reflect the `readme` guard and README rules; the next task can update `GLOSSARY.md`, living docs under `docs/`, and `README.md`.

### Task 3

- Phase 1 documentation is complete and `good-vibes docs lint` / `good-vibes check --fast` pass.
- Phase 2 can proceed with auditing and rewriting `README.md` under `amends: [readme]`.

## Files touched

- `.agents/skills/gv-docs/SKILL.md`
- `.agents/skills/gv-implement/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `AGENTS.md`
- `GLOSSARY.md`
- `docs/concepts/living-docs.md`
- `docs/reference/change-files.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/check/check_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/doc.go`
- `internal/docs/docs_test.go`
- `internal/docs/index.go`
- `internal/docs/lint.go`
- `internal/docs/tree.go`
- `internal/templates/files/agents.md`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/files/skills/implement/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/golden/agents.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/implement/SKILL.md`
- `internal/templates/testdata/golden/skills/propose/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: docs reused; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
