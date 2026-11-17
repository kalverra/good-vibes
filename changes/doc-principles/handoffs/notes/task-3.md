# Task 3 handoff

## Done

- `Scan.FixSummaries(limit)` in `internal/docs/frontedit.go` rewrites an ADR's summary with the Decision section's first
  sentence, or the title when that sentence fails `summaryProblem` at the configured cap. It leaves every other line
  alone through `setFrontMatterKey`, a line-based editor that replaces a top-level key and its indented block, inserts a
  missing key before the closing delimiter, and keeps CRLF endings.
- `decisionSummary` now routes through the exported `DecisionSummary(body, title, limit)`, so `RenderDecision` falls back
  to the title when the first sentence is over `DefaultSummaryMax` (240) or otherwise fails the rule. The fixer and the
  renderer share one predicate.
- `docs lint --fix` is back and calls `FixSummaries` alone. It prints `fixed <path>` per rewritten doc, rescans before
  linting so the report reflects the new summaries, and then reports what remains. The `Long`, `Example`, and flag help
  name the action; a concept doc with a bad summary is still reported and never touched.
- Ran `docs lint --fix` on this repo: it repaired four ADRs from their Decision sentences (`fast-test-suites`,
  `phase-notes-from-tasks`, `reuse-check-results`, `simplify-implement-agent-selection`) and gave `reviewer-feedback` its
  title, because its Decision first sentence is over 240 characters. `docs index` regenerated `docs/llms.txt` with the
  new summaries. `docs lint --all`, `docs names`, and `docs generate --check` are clean.
- Docs: the generated `commands-docs` row now reads `lint [--all] [--fix]`; `docs/reference/commands.md` has the `--fix`
  sentence; `docs/reference/doc-front-matter.md` says what the fixer rewrites; `README.md` has the `--fix` example line
  back.
- Tests: `TestSetFrontMatterKey*` pins replace/insert/CRLF/no-front-matter; `TestFixSummaries` pins the byte-for-byte
  rewrite, the concept skip, a clean lint after the fix, and a no-op second run; `TestFixSummariesFallsBackToTitle` and
  `TestRenderDecisionFallsBackToTitle` pin the title fallback; `TestDocsLintFixSummaries` covers the CLI path. Lint and
  `go test ./...` pass.

## Deviations

None.

## Open issues

- `--fix` repairs any decision doc the scan loads, not only files git reports as changed. That is deliberate for a
  migration, and the changed set is snapshotted before the rewrite, so a repaired untouched doc keeps the existing
  severity.
- If an ADR's title also exceeds `docs.lint.summary_max`, the fallback still fails the rule and the second run is a
  no-op, so the finding stays for a person to edit.
- `FixSummaries` falls back to title, then id, then docs-relative path; `RenderDecision` falls back to title, then id. A
  loaded doc with no title is already a front-matter finding.

## Next-phase notes

- The summary fixer lives in `frontedit.go` and is the only `--fix` action. A later fixer should join the same flag
  branch in `docsLintCmd` rather than add a second flag.
- `summaryProblem` remains the one predicate for the finding and both fallbacks; keep the fixer using `DecisionSummary`
  and `summaryProblem` rather than restating the checks.
- Task 1's five-ADR open issue is closed: `docs lint --all` reports no `summary` findings.
