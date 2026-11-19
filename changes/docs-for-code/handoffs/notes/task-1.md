## Done

- Added `Touched []string` (`yaml:"touched,omitempty"`) to `docs.FrontMatter` in `internal/docs/doc.go`.
- Added `Touched` and `Related` fields to `docs.Decision` and wired them into `RenderDecision` in `internal/docs/decision.go`.
- Added `lintTouched` in `internal/docs/coverage.go` (decision-only, plain project-relative path shape and uniqueness checks via shared `lintPlainPaths`/`plainPathProblem`, no `os.Stat` check) and wired it into `lintDoc` in `internal/docs/lint.go`.
- Skipped missing-id errors on `related` for `decision` docs in `internal/docs/lint.go`.
- Added unit tests for `RenderDecision` provenance and `touched`/`related` lint rules in `internal/docs/docs_test.go` and `internal/docs/coverage_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `docs.Decision` now accepts `Touched` and `Related` directly, ready for `internal/change/done.go` and `internal/cli/done.go` in the next task.
