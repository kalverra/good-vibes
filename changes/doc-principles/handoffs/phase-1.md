# Phase 1: Phase 1: Plain summaries

## Done

### Task 1: Add the `summary` lint rule and `docs.lint.summary_max` (default 240, `0` turns the cap off) with config validation, the defaults row, and the regenerated config key table; update the lint rules list in `docs/reference/doc-front-matter.md`

- `summary` lint rule in `internal/docs/lint.go`, called from `lintDoc` for every doc, high-level docs included. It
  reports a fence, a second line, or a rune count over the cap. `summaryProblem` holds the predicate so the phase's fix
  step can reuse it.
- `docs.lint.summary_max` on `config.LintConfig`, default 240 in `internal/config/defaults.toml`, `0` turns the cap
  off, and `validateDocs` rejects a negative value. `docs.DefaultSummaryMax` names the shipped 240.
- Regenerated `docs/reference/config.md` with the `docs.lint.summary_max` row, and added the `summary` bullet to the
  lint rules list in `docs/reference/doc-front-matter.md`.
- Tests: `TestLintSummary` and `TestLintSummaryCapOff` in `internal/docs/docs_test.go`; the default and negative-value
  checks in `internal/config/config_test.go`. `testConfig` now sets `SummaryMax`, so fixture docs keep the shipped cap.

### Task 2: Remove the retired keys: drop `sources` and `last_verified` from `docs.FrontMatter`, delete `internal/docs/retired.go`, the `Retired` field, the `retired` rule, and `FixRetired`, and confirm no doc or template carries either key; remove the retired-keys text from `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`, and `docs/reference/commands.md`

- `docs.FrontMatter` drops `sources` and `last_verified`; `Doc.Retired`, `internal/docs/retired.go`, the `retired` rule,
  and `FixRetired` are gone. Strict decoding now rejects either key, so `Load` fails and lint reports one `front-matter`
  finding whose message names the key.
- `docs lint` has no `--fix` flag left to run, so the command, its help, and its examples lost it, and
  `docs/reference/commands.md`'s generated command row was regenerated without `[--fix]`.
- Removed the retired-keys text from `docs/concepts/living-docs.md` (front matter paragraph),
  `docs/reference/doc-front-matter.md` (the `## Retired keys` section and the lint-list bullet), and
  `docs/reference/commands.md` (the linter sentence and the `--fix` sentence). The `--fix` example line is also gone from
  `README.md`.
- Tests: the `TestLintRules` case became `retired key`, expecting `front-matter` with `sources` in the message;
  `TestFixRetired` is deleted; `TestDocsLintFixRemovesRetiredKeys` became `TestDocsLintRejectsRetiredKeys`.
  `validDoc`, `TestFixRetired`'s neighbours, and `done_test` lost the removed field, and `templates_test` now asserts the
  rendered doc templates carry neither key.
- Checked every doc and template for the keys: no front matter or template has one. Only ADR prose names them
  (`doc-impact-review`, `doc-coverage`, `adr-close-out`), which stays as history.

### Task 3: Add `Scan.FixSummaries` as the only `docs lint --fix` action, on a line-based front matter editor in `internal/docs/frontedit.go`, give `decisionSummary` the title fallback, run `docs lint --fix` on this repo to repair the broken ADR summaries, and run `docs index`; update the `docs lint` help, `docs/reference/commands.md`, and `docs/reference/doc-front-matter.md`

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

### Task 1

- The design lists the fence, line-break, and length checks as separate bullets. The implementation reports only the
  first that applies, in that order, so one broken summary gives one `summary` finding, as the verification section
  asks. A YAML block scalar that holds a Mermaid fence reports the fence, not the line break.
- `docs.DefaultSummaryMax` landed in this task rather than with the fix step, because the tests need a name for the
  shipped cap. The number still lives in `defaults.toml`; config cannot import `docs` without a cycle, so the two copies
  stay in step by review.

### Task 2

- The task deletes `FixRetired` but not the flag that called it. A `--fix` flag with no fixer would be a no-op, so the
  flag, its registration, help, and example went too. Task 3 adds both back with `FixSummaries`.
- Removed the whole `## Retired keys` section from `docs/reference/doc-front-matter.md`, including its closing paragraph
  about a doc being re-read. That paragraph contrasted with `last_verified`; the doc-impact rule it described lives in
  `docs/concepts/living-docs.md#doc-impact`.
- `internal/templates/templates_test.go` asserted `doc.Meta.LastVerified` was empty. The field is gone, so the test now
  asserts the rendered template text holds neither key; the strict load that precedes it already fails on the key.

## Open issues

### Task 1

- Five existing ADRs still fail the new rule: `fast-test-suites`, `phase-notes-from-tasks`, `reuse-check-results`,
  `reviewer-feedback`, and `simplify-implement-agent-selection`. `docs lint` warns on them and exits 0; `docs lint --all`
  errors until task 3 repairs them.
- A hand-built `config.LintConfig{}` has `SummaryMax == 0`, which means the cap is off, not 240. Only `config.Load`
  applies the default. Any new lint fixture should set `SummaryMax` explicitly, as `testConfig` does.
- The rule treats any `\r\n` inside the parsed value as a second line. A folded YAML `>` block becomes spaces and is
  not caught; the design names only the `|` block.

### Task 2

- `docs lint --all` still errors on the five ADR summaries task 1 found; `docs lint` warns and exits 0. Task 3 repairs
  them.
- A project that never ran the old `docs lint --fix` now fails to load every doc that still has one of the keys, with
  `field sources not found in type docs.FrontMatter`. The design accepts the break; the error names the key, and the only
  repair is deleting the line by hand until task 3 ships a fixer.
- Between this task and task 3 the CLI has no fix path at all. Nothing in the repo calls it, but do not tag or release
  from this state.

### Task 3

- `--fix` repairs any decision doc the scan loads, not only files git reports as changed. That is deliberate for a
  migration, and the changed set is snapshotted before the rewrite, so a repaired untouched doc keeps the existing
  severity.
- If an ADR's title also exceeds `docs.lint.summary_max`, the fallback still fails the rule and the second run is a
  no-op, so the finding stays for a person to edit.
- `FixSummaries` falls back to title, then id, then docs-relative path; `RenderDecision` falls back to title, then id. A
  loaded doc with no title is already a front-matter finding.

## Next-phase notes

### Task 1

- Task 2 removes `sources` and `last_verified`; `validDoc` in `internal/docs/docs_test.go` still carries both and the
  `TestLintRules` retired-keys case depends on them. Drop the fixture keys and that case together.
- Task 3's `FixSummaries` can call `summaryProblem(summary, docs.DefaultSummaryMax)` to decide whether the candidate
  sentence passes, and `decisionSummary` can use the same call for its title fallback. The finding message and the
  predicate then cannot drift.
- After task 3 runs `docs lint --fix` on this repo, `docs lint --all` should be clean of `summary` findings.

### Task 2

- Task 3 must register `--fix` again, wire `FixSummaries` as its only action, update the `docs lint` `Long` and `Example`,
  regenerate the `commands-docs` region in `docs/reference/commands.md`, write the `--fix` sentence there, and restore a
  `--fix` line in `README.md`'s docs command list.
- `TestDocsLintRejectsRetiredKeys` in `internal/cli/cli_test.go` is the CLI-level check that a `sources` doc fails; a
  `--fix`-on-an-ADR test belongs beside it in task 3.
- The yaml error message includes `line N: field sources not found...`, so any assertion should match the key name, not
  the whole message.

### Task 3

- The summary fixer lives in `frontedit.go` and is the only `--fix` action. A later fixer should join the same flag
  branch in `docsLintCmd` rather than add a second flag.
- `summaryProblem` remains the one predicate for the finding and both fallbacks; keep the fixer using `DecisionSummary`
  and `summaryProblem` rather than restating the checks.
- Task 1's five-ADR open issue is closed: `docs lint --all` reports no `summary` findings.

## Files touched

- `README.md`
- `docs/concepts/living-docs.md`
- `docs/decisions/fast-test-suites.md`
- `docs/decisions/phase-notes-from-tasks.md`
- `docs/decisions/reuse-check-results.md`
- `docs/decisions/reviewer-feedback.md`
- `docs/decisions/simplify-implement-agent-selection.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/change/done_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/decision.go`
- `internal/docs/doc.go`
- `internal/docs/docs_test.go`
- `internal/docs/frontedit.go`
- `internal/docs/frontedit_internal_test.go`
- `internal/docs/lint.go`
- `internal/docs/retired.go`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: lint 6.3s, test 47.1s, docs 1.3s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
