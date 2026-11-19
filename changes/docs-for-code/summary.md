---
slug: docs-for-code
run: 20261119-170204-docs-for-code
outcome: done
generated: 2026-11-19T17:47:27Z
---

# Run summary: docs-for-code

## Outcome

- Status: done
- Branch: docs-for-code
- Close-out: written
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 2
- Checkpoints: 7
- Duration: 25m44s
- Cost: $—
- Fresh input tokens: 1263883
- Cache read tokens: 9290909
- Cache write tokens: 0
- Output tokens: 106921

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 10661713 | $— |

## Phases

### Phase 1: Add historical provenance to ADRs and capture it in `done`

Tasks:

- [x] Add `Touched` to `docs.FrontMatter` (`internal/docs/doc.go`) and `Touched`/`Related` to `docs.Decision` and `RenderDecision` (`internal/docs/decision.go`); add `lintTouched` in `internal/docs/coverage.go` (decision-only, path shape only, no existence check) and skip missing-id errors on `related` for `decision` docs in `internal/docs/lint.go`, with unit tests.
- [x] Add `DoneProvenance` to `change.DoneOptions` (`internal/change/done.go`) and populate it in `internal/cli/done.go` from the run diff (`run.Base` to branch/`HEAD`) with fallback to handoff `Files touched`, collapsing code paths to directories and collecting touched/checked living doc IDs, with unit and CLI tests.
- [x] Docs: document `touched` and ADR provenance in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`, and add a `Provenance` entry to `GLOSSARY.md` if coined.

Phase totals: 3 checkpoints, 11m12s, $—, 349314 input / 4985 output / 295679 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `Touched` to `docs.FrontMatter` (`internal/docs/doc.go`) and `Touched`/`Related` to `docs.Decision` and `RenderDecision` (`internal/docs/decision.go`); add `lintTouched` in `internal/docs/coverage.go` (decision-only, path shape only, no existence check) and skip missing-id errors on `related` for `decision` docs in `internal/docs/lint.go`, with unit tests.

- Added `Touched []string` (`yaml:"touched,omitempty"`) to `docs.FrontMatter` in `internal/docs/doc.go`.
- Added `Touched` and `Related` fields to `docs.Decision` and wired them into `RenderDecision` in `internal/docs/decision.go`.
- Added `lintTouched` in `internal/docs/coverage.go` (decision-only, plain project-relative path shape and uniqueness checks via shared `lintPlainPaths`/`plainPathProblem`, no `os.Stat` check) and wired it into `lintDoc` in `internal/docs/lint.go`.
- Skipped missing-id errors on `related` for `decision` docs in `internal/docs/lint.go`.
- Added unit tests for `RenderDecision` provenance and `touched`/`related` lint rules in `internal/docs/docs_test.go` and `internal/docs/coverage_test.go`.

### Task 2: Add `DoneProvenance` to `change.DoneOptions` (`internal/change/done.go`) and populate it in `internal/cli/done.go` from the run diff (`run.Base` to branch/`HEAD`) with fallback to handoff `Files touched`, collapsing code paths to directories and collecting touched/checked living doc IDs, with unit and CLI tests.

- Added `DoneProvenance` (`Touched`, `Related`) and `DoneOptions.Provenance` in `internal/change/done.go`, threading them through `PlanDone` and `renderADR` to `docs.RenderDecision`.
- Added `Repo.ChangedBetween(base, head)` in `internal/gitx/gitx.go` to return sorted project-relative slash paths between two revisions without touching the git index.
- Updated `internal/cli/done.go` to scan docs once per `done` call and populate `DoneOptions.Provenance` from `run.Base` to `run.Branch`/`HEAD`, falling back to `Files touched` bullets in `changes/<slug>/handoffs/phase-*.md`.
- Excluded `changes/<slug>`, `.good-vibes`, and `docs` from `Touched` while collapsing remaining file paths to parent directories (keeping top-level filenames), and collected `Related` living doc IDs from changed paths and `summary.md` `## Docs checked`.
- Added unit and CLI tests in `internal/gitx/gitx_test.go`, `internal/change/done_test.go`, and `internal/cli/cli_test.go`.

### Task 3: Docs: document `touched` and ADR provenance in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`, and add a `Provenance` entry to `GLOSSARY.md` if coined.

The worker wrote no notes.

### Phase 2: Add `good-vibes docs for` reverse lookup and agent guidance

Tasks:

- [x] Implement `Scan.ForPaths` in `internal/docs/lookup.go` (matching living docs via `covers` and ADRs via `touched` and transitive `related`), add optional git-history ADR lookup in `internal/gitx/`, and wire `good-vibes docs for <path...>` (`--type`, `--json`, `--git`) in `internal/cli/docs_cmds.go`, with unit and CLI tests.
- [x] Update `internal/templates/files/agents.md`, `AGENTS.md`, `internal/templates/files/skills/design/SKILL.md`, `internal/templates/files/skills/implement/SKILL.md`, and `.agents/skills/gv-{design,implement}/SKILL.md` to recommend `good-vibes docs for <path>` before editing unfamiliar code, with template tests passing.
- [x] Docs: regenerate `docs/reference/commands.md` via `good-vibes docs generate` and document `good-vibes docs for` in `docs/concepts/living-docs.md`.

Phase totals: 4 checkpoints, 13m42s, $—, 9553320 input / 92280 output / 8616206 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Implement `Scan.ForPaths` in `internal/docs/lookup.go` (matching living docs via `covers` and ADRs via `touched` and transitive `related`), add optional git-history ADR lookup in `internal/gitx/`, and wire `good-vibes docs for <path...>` (`--type`, `--json`, `--git`) in `internal/cli/docs_cmds.go`, with unit and CLI tests.

The worker wrote no notes.

### Task 5: Update `internal/templates/files/agents.md`, `AGENTS.md`, `internal/templates/files/skills/design/SKILL.md`, `internal/templates/files/skills/implement/SKILL.md`, and `.agents/skills/gv-{design,implement}/SKILL.md` to recommend `good-vibes docs for <path>` before editing unfamiliar code, with template tests passing.

The worker wrote no notes.

### Task 6: Docs: regenerate `docs/reference/commands.md` via `good-vibes docs generate` and document `good-vibes docs for` in `docs/concepts/living-docs.md`.

The worker wrote no notes.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/change-lifecycle.md — updated
- docs/concepts/living-docs.md — updated
- docs/concepts/orchestrated-runs.md — still true: the additions in `internal/gitx` (`Repo.ChangedBetween` and `Repo.DecisionSlugsForPaths`) serve `done` provenance and `docs for --git` and do not change orchestrated run behavior. (agy@gemini-4-neon-medium)
- docs/guides/agent-access.md — still true: it documents how `good-vibes guide` and `skills install`/`remove` deliver embedded instructions and skills, which is unchanged by adding the `docs for` guidance inside `agents.md` and the design/implement skills. (agy@gemini-4-neon-medium)
- docs/reference/commands.md — updated
- docs/reference/doc-front-matter.md — updated
