# Phase 5: Phase 5: Remove legacy effort, migrate active changes, and update templates, skills, and docs

## Done

### Task 10: Remove legacy `effort` types, fields, parsing, config keys, validation, and tests across `internal/change`, `internal/config`, `internal/check`, `internal/implement`, and `internal/tui`, and migrate active `changes/*/proposal.md` and `changes/*/design.md` files from `effort` to `complexity` and `risk` so `good-vibes check` passes.

- Removed legacy `effort` types, fields, parsing, validation, and tests from `internal/change`, `internal/config` (including `defaults.toml`), `internal/check`, `internal/implement`, and `internal/tui` test comments.
- Removed the remaining `Effort` fields, helpers, and legacy effort tests from `internal/runview` and `internal/cli` (`implement_internal_test.go`, `implement_test.go`) that depended on the removed types.
- Migrated all active `changes/*/proposal.md` and `changes/*/design.md` files from `effort` to `complexity` and `risk` (removing design-level `Effort:` lines and adding per-phase `Complexity:` and `Risk:` ratings).
- Regenerated the `config-keys` region in `docs/reference/config.md` to match the updated `internal/config/defaults.toml`.

### Task 11: Update proposal/design templates (`internal/templates/files/proposal.md`, `design.md`) and embedded/installed propose and design skills (`internal/templates/files/skills/{propose,design}/SKILL.md`, `.agents/skills/gv-{propose,design}/SKILL.md`) with complexity and risk rubrics anchored in agent failure modes and automated verification coverage.

- Updated `internal/templates/files/proposal.md` to replace `# effort: easy | medium | hard` with `# complexity: low | medium | high` and `# risk: low | medium | high`, and updated the `## Decision` prompt comment to explain both axes.
- Updated `internal/templates/files/design.md` to instruct authors to rate each phase with `Complexity:` and `Risk:` under its heading rather than at the design level.
- Updated both embedded and installed propose skills (`internal/templates/files/skills/propose/SKILL.md` and `.agents/skills/gv-propose/SKILL.md`) with `complexity` and `risk` rubrics anchored in agent failure modes and automated verification coverage.
- Updated both embedded and installed design skills (`internal/templates/files/skills/design/SKILL.md` and `.agents/skills/gv-design/SKILL.md`) with per-phase `Complexity:` and `Risk:` rubrics and explicit guidance against design-level ratings.

### Task 12: Docs: amend `GLOSSARY.md` (replace `Effort` with `Complexity` and `Risk`; update `Start plan` to `by-rating roster`), amend `README.md` (update the `Key features` routing bullet), update living docs in `docs/` (`config`, `change-files`, `commands`, `change-lifecycle`, `orchestrated-runs`, `implement-sessions`, `getting-started`, `herdr`), and regenerate `docs/reference/config.md` and `docs/llms.txt`.

- Amended `GLOSSARY.md` (replaced `Effort` with `Complexity` and `Risk`, and updated `Start plan` to `by-rating roster`) and `README.md` (updated the `Key features` routing bullet).
- Updated living docs across `docs/reference/` (`config.md`, `change-files.md`, `commands.md`), `docs/concepts/` (`change-lifecycle.md`, `orchestrated-runs.md`, `implement-sessions.md`), and `docs/guides/` (`getting-started.md`, `herdr.md`) from `effort` to `complexity` and `risk`.
- Regenerated `docs/reference/config.md` (`docs generate`), `docs/llms.txt` (`docs index`), and `docs/decisions/llms.txt`.
- Verified `docs lint`, `docs names`, `docs fences`, `docs generate --check`, and `good-vibes check` all pass with 0 errors.

## Deviations

### Task 10

- Also removed legacy `Effort` fields and tests in `internal/runview` (`runview.go`, `runview_test.go`) and `internal/cli` (`implement_internal_test.go`, `implement_test.go`), and regenerated `docs/reference/config.md` `config-keys` early, because dropping `change.Effort`, `config.ImplementConfig.Effort`, and `implement.Brief.Effort` would otherwise break compilation and `config-keys` generation checks.

## Open issues

### Task 10

- `go run ./cmd/good-vibes check` passes all active `changes/` validation, but still exits non-zero on `docs/reference/config.md` (`names-config-keys` and `fences-toml` for `implement.effort`) until Task 12 updates `docs/`.

## Next-phase notes

### Task 10

- Task 11 can update proposal/design templates and propose/design skills, and Task 12 can clear the remaining `implement.effort` doc references and warnings in `docs/`, `README.md`, and `docs/llms.txt`.

### Task 11

Task 12 can update `docs/`, `README.md`, and `docs/llms.txt` to replace the remaining `effort` references with `complexity` and `risk`.

### Task 12

All Phase 5 tasks are complete; the change is ready for the final gate.

## Files touched

- `.agents/skills/gv-design/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `GLOSSARY.md`
- `README.md`
- `changes/design-accept/proposal.md`
- `changes/doc-review/design.md`
- `changes/doc-review/proposal.md`
- `changes/land-batch/proposal.md`
- `changes/publish-prs/proposal.md`
- `changes/review-analysis/design.md`
- `changes/review-analysis/proposal.md`
- `changes/review-prs/proposal.md`
- `changes/shared-check-slots/design.md`
- `changes/shared-check-slots/proposal.md`
- `changes/stacked-runs/proposal.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/getting-started.md`
- `docs/guides/herdr.md`
- `docs/llms.txt`
- `docs/reference/change-files.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/change/change_test.go`
- `internal/change/effort.go`
- `internal/change/effort_test.go`
- `internal/change/proposal.go`
- `internal/change/todo.go`
- `internal/change/todo_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/implement/implement.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/templates/files/design.md`
- `internal/templates/files/proposal.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-10, task-11, task-12
- Verify: verify passed: docs 2s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
