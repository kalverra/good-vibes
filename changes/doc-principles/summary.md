---
slug: doc-principles
run: 20261117-181551-doc-principles
outcome: done
generated: 2026-11-17T19:08:36Z
---

# Run summary: doc-principles

## Outcome

- Status: done
- Branch: doc-principles
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 12 of 12
- Phases: 5
- Checkpoints: 12
- Duration: 50m19s
- Cost: $0.91
- Fresh input tokens: 1016837
- Cache read tokens: 43637034
- Cache write tokens: 0
- Output tokens: 286369

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 44940240 | $0.91 |

## Phases

### Phase 1: Plain summaries

Tasks:

- [x] Add the `summary` lint rule and `docs.lint.summary_max` (default 240, `0` turns the cap off) with config validation, the defaults row, and the regenerated config key table; update the lint rules list in `docs/reference/doc-front-matter.md`
- [x] Remove the retired keys: drop `sources` and `last_verified` from `docs.FrontMatter`, delete `internal/docs/retired.go`, the `Retired` field, the `retired` rule, and `FixRetired`, and confirm no doc or template carries either key; remove the retired-keys text from `docs/concepts/living-docs.md`, `docs/reference/doc-front-matter.md`, and `docs/reference/commands.md`
- [x] Add `Scan.FixSummaries` as the only `docs lint --fix` action, on a line-based front matter editor in `internal/docs/frontedit.go`, give `decisionSummary` the title fallback, run `docs lint --fix` on this repo to repair the broken ADR summaries, and run `docs index`; update the `docs lint` help, `docs/reference/commands.md`, and `docs/reference/doc-front-matter.md`

Phase totals: 3 checkpoints, 12m46s, $0.22, 10696359 input / 68554 output / 10435030 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Type budgets

Tasks:

- [x] Add `max_lines`, `max_spans_per_100_lines`, and `allowed_fences` to `config.DocType` with validation and zero defaults, `markdown.WrittenLines`, and the `budget-lines`, `budget-spans`, and `budget-fences` rules reading `tested-examples`' `markdown.Fences`; update `docs/reference/config.md`, `docs/reference/doc-front-matter.md`, and the defaults key rows, and add **Doc budget** to `GLOSSARY.md`
- [x] Add the `budget` front matter override with `max_lines`, `max_spans_per_100_lines`, `extra_fences`, and a required `reason`, and the `budget-override` rule for a missing reason and a stale override; document the field in `docs/reference/doc-front-matter.md` and add **Budget override** to `GLOSSARY.md`
- [x] Add `diagram_sections` to `config.DocType` (empty by default), move the diagram loop out of `lintHighLevelDoc` into a shared `lintDiagrams`, and call it for doc types; document the key in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`

Phase totals: 3 checkpoints, 13m34s, $0.21, 10454270 input / 66133 output / 10222854 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `max_lines`, `max_spans_per_100_lines`, and `allowed_fences` to `config.DocType` with validation and zero defaults, `markdown.WrittenLines`, and the `budget-lines`, `budget-spans`, and `budget-fences` rules reading `tested-examples`' `markdown.Fences`; update `docs/reference/config.md`, `docs/reference/doc-front-matter.md`, and the defaults key rows, and add **Doc budget** to `GLOSSARY.md`

- `config.DocType` has `max_lines`, `max_spans_per_100_lines`, and `allowed_fences`. `Load` rejects a negative line or
  span cap and a blank allowed-fence entry; omitted keys stay zero or empty, so every type starts with no budget.
- `markdown.WrittenLines` counts every body line, blank ones and fence lines included, and leaves out the lines inside a
  `good-vibes:generated` region body. The two markers still count, and a marker inside a fence is a sample, not a region.
- `lintBudgets` in `internal/docs/lint.go` reports `budget-lines`, `budget-spans`, and `budget-fences` for docs-tree
  types. Spans use `markdown.CodeSpans` and divide by `max(lines, 100)`. Fences use `markdown.Fences`, skip generated
  fences, treat a bare fence as `text`, ignore case in the allowed list, and name the file line.
- Docs: `docs/reference/config.md` describes the three keys and the regenerated config-key table has their rows.
  `docs/reference/doc-front-matter.md` lists the three rules and says they are off until a type sets them. `GLOSSARY.md`
  defines **Doc budget**.
- Tests: `TestWrittenLines` pins blanks, fences, generated bodies, and a marker inside a fence. `TestLintBudgets` pins
  every rule, the short-doc divisor, generated regions, the bare fence, case, and the no-budget case. Config tests pin
  the loaded values, zero defaults, and the three validation errors. Lint, `go test ./...`, `docs lint --all`, and
  `docs generate --check` pass.

### Task 5: Add the `budget` front matter override with `max_lines`, `max_spans_per_100_lines`, `extra_fences`, and a required `reason`, and the `budget-override` rule for a missing reason and a stale override; document the field in `docs/reference/doc-front-matter.md` and add **Budget override** to `GLOSSARY.md`

- `docs.FrontMatter` has `Budget *Budget`, with `max_lines`, `max_spans_per_100_lines`, `extra_fences`, and `reason`. Strict
  decoding covers the nested keys, so a typo under `budget` fails to load as a `front-matter` finding.
- `lintBudgets` measures a doc once, checks it against the type's limits, and merges the override through `limitsFor`.
  `budget-lines`, `budget-spans`, and `budget-fences` report under the effective limits. `budget-override` reports a
  missing reason, a negative cap, a blank `extra_fences` entry, and an override the doc no longer needs ("fits its type
  budget; remove the override"). An empty allowed-fence list means "any", so `extra_fences` cannot narrow it.
- Docs: `docs/reference/doc-front-matter.md` has the `budget` field row, a **Budget overrides** section, a `budget-override`
  entry in the lint list, and a link from the budget paragraph. `GLOSSARY.md` defines **Budget override**.
- Tests: `TestLintBudgetOverride` pins every path (raise, `0` to lift, missing reason, stale, unbudgeted type, span raise,
  still-too-low, extra fence, extra fence leaving the rest checked, negative cap, blank fence). `TestLoadBudgetOverride`
  pins the decoded values, and `TestLintRules` pins an unknown budget key. Lint, `go test ./...`, `docs lint --all`, and
  `docs generate --check` pass.

### Task 6: Add `diagram_sections` to `config.DocType` (empty by default), move the diagram loop out of `lintHighLevelDoc` into a shared `lintDiagrams`, and call it for doc types; document the key in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`

- `config.DocType` has `DiagramSections []string` under `diagram_sections`, empty by default; `Load` decodes it and the
  config key table lists it.
- The diagram loop left `lintHighLevelDoc` for `lintDiagrams(body, required, diagramSections, add)`. `lintDoc` calls it
  for docs-tree types right after `lintSections`, and `lintHighLevelDoc` calls it with its own config. A missing listed
  section is one `section` finding (the section rule owns it when it is also required); a section with no Mermaid fence
  is a `diagram` finding. Messages are unchanged.
- Docs: `docs/reference/config.md` has the key row and a `diagram_sections` paragraph under **Doc types**.
  `docs/reference/doc-front-matter.md` names the rule under **Doc types**, in the lint list, and in the paragraph on
  which rules are off by default.
- Tests: `TestLintDiagrams` pins the missing section, the required-and-diagram section reported once, a text fence, a
  Mermaid fence, and an empty list. `TestLoadAllowsNewDocTypes` pins the decoded list and the zero default.

### Phase 3: Tables that should be generated

Tasks:

- [x] Add `markdown.Tables` and the `hand-table` rule in `Scan.Lint`, using `compileVocabs` order, a three-row floor, and `docs.names.exclude`; describe it in `docs/concepts/living-docs.md` and the lint rules list in `docs/reference/doc-front-matter.md`

Phase totals: 1 checkpoints, 4m13s, $0.08, 3841973 input / 26160 output / 3752164 cache read / 0 cache write tokens

Checkpoints: task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add `markdown.Tables` and the `hand-table` rule in `Scan.Lint`, using `compileVocabs` order, a three-row floor, and `docs.names.exclude`; describe it in `docs/concepts/living-docs.md` and the lint rules list in `docs/reference/doc-front-matter.md`

- Added `markdown.Tables`, which returns each pipe table's header line and body first-column cells, skipping fences, HTML comments, generated regions, and indented code.
- Added the `hand-table` rule to `Scan.Lint`: three or more body rows, every first cell exactly one code span, and every span owned by the same vocabulary pattern in `compileVocabs` order. Docs under `docs.names.exclude` are skipped.
- Compiled vocabularies once per `Lint` call and passed the rules into `lintDoc`, so the rule reads patterns and never runs a list command.
- Documented the rule in the Generated regions section of `docs/concepts/living-docs.md` and in the lint rules list of `docs/reference/doc-front-matter.md`.
- Added parser and rule tests, including the floor, mixed vocabularies, prose cells, generated and fenced tables, exclusions, file-line numbers, and first-pattern-wins order.

### Phase 4: Split the ADR map

Tasks:

- [x] Add `own_map` to `config.DocType` (default `true` on `decision`), `Scan.Maps`, the per-type map at `<type dir>/llms.txt`, the link line in the main map, `docs index` writing every map, and `Tree.StaleIndexes` with one `check` warning per stale map; regenerate `docs/llms.txt` and `docs/decisions/llms.txt`; update "The map" in `docs/concepts/living-docs.md`, `docs index` in `docs/reference/commands.md`, `docs/reference/config.md`, and the map step in the `docs` skill (both copies and the golden file), and add **ADR map** to `GLOSSARY.md`
- [x] Prove the final reviewer's `DocsMap` holds no ADR entry with a run test, and add the line to `internal/orchestrate/prompts/final-reviewer.md` that an added or raised budget override is a `[Docs]` finding unless its reason holds; update "Doc impact" in `docs/concepts/living-docs.md`

Phase totals: 2 checkpoints, 7m38s, $0.14, 6963118 input / 40971 output / 6811814 cache read / 0 cache write tokens

Checkpoints: task-8, task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 8: Add `own_map` to `config.DocType` (default `true` on `decision`), `Scan.Maps`, the per-type map at `<type dir>/llms.txt`, the link line in the main map, `docs index` writing every map, and `Tree.StaleIndexes` with one `check` warning per stale map; regenerate `docs/llms.txt` and `docs/decisions/llms.txt`; update "The map" in `docs/concepts/living-docs.md`, `docs index` in `docs/reference/commands.md`, `docs/reference/config.md`, and the map step in the `docs` skill (both copies and the golden file), and add **ADR map** to `GLOSSARY.md`

- Added `own_map` to `config.DocType`, defaulted it on `decision`, and documented it in the generated config key table and the doc types section of `docs/reference/config.md`.
- Added `Scan.Types`, `docs.Map`, `Scan.Maps`, and the per-type map at `<dir>/llms.txt`. `Scan.LLMSTxt` stays the main map, which now holds one `[Decision map](decisions/llms.txt)` link in place of the ADR list.
- `Tree.WriteIndex` writes every map and prints each path; `Tree.StaleIndexes` replaces `IndexOutdated` and returns every stale or missing generated file relative to the project root. `check` reports one `index` warning per stale map and still stays silent when the main map is missing.
- Regenerated `docs/llms.txt` and the new `docs/decisions/llms.txt`, and updated "The map" in `docs/concepts/living-docs.md`, the `docs index` paragraph in `docs/reference/commands.md`, both copies of the `docs` skill and its golden file, and **ADR map** in `GLOSSARY.md`.
- Added tests for main and own maps, ADR-only changes, missing maps, the check warning, the CLI output, and the decision default.

### Task 9: Prove the final reviewer's `DocsMap` holds no ADR entry with a run test, and add the line to `internal/orchestrate/prompts/final-reviewer.md` that an added or raised budget override is a `[Docs]` finding unless its reason holds; update "Doc impact" in `docs/concepts/living-docs.md`

- Added `TestRunFinalReviewDocsMapOmitsADRs`, a full run test that commits an ADR before the run base and proves the final reviewer's `DocsMap` holds the main map's `[Decision map](decisions/llms.txt)` link but neither the ADR title nor its path.
- Added the final reviewer line that an added or raised `budget` override is a `[Docs]` finding unless its reason holds.
- Updated "Doc impact" in `docs/concepts/living-docs.md` to say the final reviewer also treats an added or raised `budget` override as a `[Docs]` finding unless its reason holds, with a link to the override reference.
- `go test ./internal/orchestrate/` and `good-vibes docs lint` pass.

### Phase 5: Principles and default budgets

Tasks:

- [x] Write the five principles, each split into what code checks and what the writer judges, in a `## Principles` section of `docs/concepts/living-docs.md` and in the `docs` skill (both copies and the golden file), with the skill's concept-diagram rule reworded to name the `diagram` finding
- [x] Move `docs/concepts/change-lifecycle.md`'s YAML and Markdown examples, with the field and grammar detail they show, into a new `docs/reference/change-files.md` (proposal front matter fields and the TODO, `Parallel:`, and `Effort:` grammar), link it from the concept, and run `docs index`; move the marker example out of `docs/concepts/living-docs.md` into `docs/reference/doc-front-matter.md`
- [x] Set the default budgets and `diagram_sections = ["Overview"]` on `concept` from the design's table in `internal/config/defaults.toml`; write an `## Overview` with a high-level Mermaid diagram into `change-lifecycle`, `implement-sessions`, `living-docs`, and `orchestrated-runs`; add budget overrides with reasons to `docs/concepts/orchestrated-runs.md`, `docs/guides/herdr.md`, and `docs/reference/config.md`, or trim one under its limit; confirm `docs lint --all` reports no `budget-*`, `diagram`, or `section` finding; update the defaults in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`

Phase totals: 3 checkpoints, 12m7s, $0.26, 12698151 input / 84551 output / 12415172 cache read / 0 cache write tokens

Checkpoints: task-10, task-11, task-12 Review fixes: 0 Integration checks: 0

#### Done

### Task 10: Write the five principles, each split into what code checks and what the writer judges, in a `## Principles` section of `docs/concepts/living-docs.md` and in the `docs` skill (both copies and the golden file), with the skill's concept-diagram rule reworded to name the `diagram` finding

- Added `## Principles` to `docs/concepts/living-docs.md` near the top: one intro paragraph, a five-row table with
  "Principle", "Code checks", and "You judge" columns, and a closing paragraph pointing a doc that trips a check at
  either making it true or adding a `budget` override with a reason.
- Added the same five principles to the `docs` skill as a `## Principles` section with one numbered item each, naming
  the findings that check it (`budget-lines`, `budget-spans`, `hand-table`, `budget-fences`, `names-path`,
  `names-<vocab>`, `summary`) and what to do about each.
- Reworded the skill's concept-diagram rule to name the findings: a missing Overview is a `section` finding, and an
  Overview with no Mermaid fence is a `diagram` finding.
- Kept `.agents/skills/docs/SKILL.md`, `internal/templates/files/skills/docs/SKILL.md`, and
  `internal/templates/testdata/golden/skills/docs/SKILL.md` byte-identical.
- `good-vibes docs lint`, `go test ./internal/templates/ ./internal/docs/ ./internal/markdown/`, and `docs index` pass.

### Task 11: Move `docs/concepts/change-lifecycle.md`'s YAML and Markdown examples, with the field and grammar detail they show, into a new `docs/reference/change-files.md` (proposal front matter fields and the TODO, `Parallel:`, and `Effort:` grammar), link it from the concept, and run `docs index`; move the marker example out of `docs/concepts/living-docs.md` into `docs/reference/doc-front-matter.md`

- Added `docs/reference/change-files.md`: the proposal front matter field table, the syntax and checks for
  `depends_on`, `tickets`, `amends`, and `effort`, the design TODO grammar with a task example, the `Parallel:` group
  grammar and rules, and the `Effort:` grammar with the three-level rubric and inheritance rules.
- Cut `docs/concepts/change-lifecycle.md` from 222 to 131 lines by replacing its YAML and Markdown examples with short
  idea-level prose and links to the new reference. The `## Proposal front matter`, `### Parallel groups`, and
  `### Effort ratings` headings stay, so existing links to them still resolve.
- Moved the `good-vibes:unchecked` marker example out of `docs/concepts/living-docs.md` into a new `## Markers` section
  of `docs/reference/doc-front-matter.md`, and pointed the concept at it.
- Repointed the two links in `docs/concepts/orchestrated-runs.md` and the `amends` link in
  `docs/reference/commands.md` from the old concept anchors to the reference where the detail now lives.
- `docs index` added `Change files` to `docs/llms.txt` under `## Reference`; `docs lint`, `docs lint --all`,
  `go test ./internal/docs/ ./internal/markdown/`, and `rumdl check docs/reference/change-files.md` pass.

### Task 12: Set the default budgets and `diagram_sections = ["Overview"]` on `concept` from the design's table in `internal/config/defaults.toml`; write an `## Overview` with a high-level Mermaid diagram into `change-lifecycle`, `implement-sessions`, `living-docs`, and `orchestrated-runs`; add budget overrides with reasons to `docs/concepts/orchestrated-runs.md`, `docs/guides/herdr.md`, and `docs/reference/config.md`, or trim one under its limit; confirm `docs lint --all` reports no `budget-*`, `diagram`, or `section` finding; update the defaults in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`

- Set the design's budgets in `internal/config/defaults.toml`: `concept` 250 lines, 60 spans per 100, Mermaid fences
  only, and a diagram in Overview; `guide` 300 lines and 60 spans; `runbook` 200 lines and 60 spans; `reference` 600
  lines; `decision` none.
- Added an `## Overview` with a high-level Mermaid diagram to `change-lifecycle`, `implement-sessions`, `living-docs`,
  and `orchestrated-runs`. `living-docs` lost its hand-written `markdown` snippet, which now links to the config
  reference instead, so every concept doc uses Mermaid alone.
- Added reasoned overrides: `orchestrated-runs` at 1200 lines, 70 spans per 100, and `toml`, `sh`, and `markdown`
  fences; `herdr` at 500 lines; `config` at 760 lines. Trimmed `change-lifecycle` under the span cap with no override.
- Documented the built-in budgets in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`, including a
  per-type defaults table and the `concept` Overview rule; the generated key table now reads `per type`.
- Updated the tests that assumed concept docs have no diagram and built-in types have no budget. `docs lint --all`,
  `docs generate --check`, `check`, and `go test ./...` pass.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/guides/agent-access.md — still true: it covers the `guide` command and skill stubs; the `docs` skill edits change its content, not how stubs are installed or reached. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: the pre-push check still warns on stale generated maps, now one `index` warning per map; "the `llms.txt` freshness warning" remains accurate, and the new `hand-table` and budget rules run in the fast doc lint as the doc describes. (claude@claude-sonnet-5-5)
- docs/guides/markdown.md — still true: it covers the rumdl standard and where linting runs; the new `markdown.Tables` and `WrittenLines` helpers are internal and change nothing it states. (claude@claude-sonnet-5-5)
