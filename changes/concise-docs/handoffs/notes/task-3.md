# Task 3

## Done

- Updated `internal/orchestrate/prompts/final-reviewer.md` under `## Docs` to instruct final reviewers to flag cross-doc duplication, local code-retelling in `docs/`, and internal helper or struct names in `GLOSSARY.md` as `[Docs]` findings.
- Updated `TestDefaultFinalReviewerTemplateDocsSection` in `internal/orchestrate/prompt_templates_test.go` to verify the new `[Docs]` checks render when `DocsMap` is present and are omitted when `DocsMap` is empty.
- Verified with `go test -v -run TestDefaultFinalReviewer ./internal/orchestrate/` (pass) and `golangci-lint run ./internal/orchestrate/...` (0 issues).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
