# Task 1 handoff

## Done

- `summary` lint rule in `internal/docs/lint.go`, called from `lintDoc` for every doc, high-level docs included. It
  reports a fence, a second line, or a rune count over the cap. `summaryProblem` holds the predicate so the phase's fix
  step can reuse it.
- `docs.lint.summary_max` on `config.LintConfig`, default 240 in `internal/config/defaults.toml`, `0` turns the cap
  off, and `validateDocs` rejects a negative value. `docs.DefaultSummaryMax` names the shipped 240.
- Regenerated `docs/reference/config.md` with the `docs.lint.summary_max` row, and added the `summary` bullet to the
  lint rules list in `docs/reference/doc-front-matter.md`.
- Tests: `TestLintSummary` and `TestLintSummaryCapOff` in `internal/docs/docs_test.go`; the default and negative-value
  checks in `internal/config/config_test.go`. `testConfig` now sets `SummaryMax`, so fixture docs keep the shipped cap.

## Deviations

- The design lists the fence, line-break, and length checks as separate bullets. The implementation reports only the
  first that applies, in that order, so one broken summary gives one `summary` finding, as the verification section
  asks. A YAML block scalar that holds a Mermaid fence reports the fence, not the line break.
- `docs.DefaultSummaryMax` landed in this task rather than with the fix step, because the tests need a name for the
  shipped cap. The number still lives in `defaults.toml`; config cannot import `docs` without a cycle, so the two copies
  stay in step by review.

## Open issues

- Five existing ADRs still fail the new rule: `fast-test-suites`, `phase-notes-from-tasks`, `reuse-check-results`,
  `reviewer-feedback`, and `simplify-implement-agent-selection`. `docs lint` warns on them and exits 0; `docs lint --all`
  errors until task 3 repairs them.
- A hand-built `config.LintConfig{}` has `SummaryMax == 0`, which means the cap is off, not 240. Only `config.Load`
  applies the default. Any new lint fixture should set `SummaryMax` explicitly, as `testConfig` does.
- The rule treats any `\r\n` inside the parsed value as a second line. A folded YAML `>` block becomes spaces and is
  not caught; the design names only the `|` block.

## Next-phase notes

- Task 2 removes `sources` and `last_verified`; `validDoc` in `internal/docs/docs_test.go` still carries both and the
  `TestLintRules` retired-keys case depends on them. Drop the fixture keys and that case together.
- Task 3's `FixSummaries` can call `summaryProblem(summary, docs.DefaultSummaryMax)` to decide whether the candidate
  sentence passes, and `decisionSummary` can use the same call for its title fallback. The finding message and the
  predicate then cannot drift.
- After task 3 runs `docs lint --fix` on this repo, `docs lint --all` should be clean of `summary` findings.
