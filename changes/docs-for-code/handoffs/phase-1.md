# Phase 1: Phase 1: Add historical provenance to ADRs and capture it in `done`

## Done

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

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `docs.Decision` now accepts `Touched` and `Related` directly, ready for `internal/change/done.go` and `internal/cli/done.go` in the next task.

### Task 2

- `docs/decisions/<slug>.md` produced by `good-vibes done` now carries `touched` and `related` front matter, ready for `Scan.ForPaths` and `good-vibes docs for` in the next task.

## Files touched

- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/done.go`
- `internal/docs/coverage.go`
- `internal/docs/coverage_test.go`
- `internal/docs/decision.go`
- `internal/docs/doc.go`
- `internal/docs/docs_test.go`
- `internal/docs/lint.go`
- `internal/gitx/gitx.go`
- `internal/gitx/gitx_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: lint reused, test reused, mod 3.8s, docs 1.1s
- Rounds used: 1 of 2; verify failures: 0
