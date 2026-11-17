# Phase 2: Phase 2: Type budgets

## Done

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

## Deviations

### Task 4

- The design said `markdown.Fences` "already skips generated regions". It returns those fences with `Generated` set, so
  the rule skips them explicitly. The Approach bullet now says so.

### Task 5

- The design does not say what an absent cap and a `0` cap mean in an override. The caps are `*int`: an absent key keeps
  the type's cap, and `0` lifts it for that doc. The front matter reference documents both.
- The design only names a blank reason for `budget-override`. The rule also rejects a negative cap and a blank
  `extra_fences` entry, matching what `config.Load` already rejects on a type table.

## Open issues

### Task 4

- The budget messages tell a writer to "add a budget override with a reason", but the override lands in task 5. Until
  then the hint names a front matter block that does not exist.
- The line count includes both generated-region markers. That follows the design ("minus the lines inside generated
  region bodies"), but a phase 5 measurement made with a different rule would differ by two lines per region.
- Every default is still off. The generated config table rows say `0` and `[]`; phase 5 must change the Default cell when
  the shipped defaults become non-zero.

### Task 5

- An override on a high-level doc is decoded and then ignored: high-level docs never run the type budget, so nothing reads
  it. It is silent, unlike the stale case on a docs-tree type.
- A doc that fails even its override still gets the "or add a budget override with a reason" hint. The wording is pinned
  by task 4 tests and the design's messages, so it did not change.
- `budget-override` has no config toggle. It follows `docs.lint.changed` and `docs.lint.existing` like every other rule.

### Task 6

- High-level docs still accept `diagram_sections` list entries that name sections no doc has; that was true before this
  task and is unchanged. Doc types behave the same way.
- A `diagram` finding has no config toggle of its own. It follows `docs.lint.changed` and `docs.lint.existing` like the
  rest of the shape rules.

## Next-phase notes

### Task 4

- `lintBudgets` already computes written lines and, when a span cap is set, the span count. Task 5 can pass the front
  matter override into it and reuse those measurements for the stale-override check.
- `markdown.Fences` marks a fence in a generated region with `Fence.Generated` instead of dropping it. Any later fence
  rule must skip that flag itself.
- `fenceAllowed` compares without case and trims each configured language; keep that behaviour when `extra_fences` joins
  the check.

### Task 5

- Phase 5 only edits the type numbers. Override numbers in the docs examples are illustrative, not repo state.
- `limitsFor(docType, override)` is the single merge point. A later budget rule should read its limits there rather than
  take the type struct.
- `measureBudget` always counts spans and fences now, even with no cap set. The cost is one linear pass over the body.

### Task 6

- Phase 5 turns the rule on for `concept` with `diagram_sections = ["Overview"]`. Each concept doc then needs an
  `## Overview` with a Mermaid fence, and those lines count against `max_lines`.
- `lintDiagrams` takes the required-section list only to avoid reporting the same missing heading twice. A later rule
  that needs a Mermaid fence elsewhere can call it with the same arguments.

## Files touched

- `GLOSSARY.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/doc.go`
- `internal/docs/docs_test.go`
- `internal/docs/lint.go`
- `internal/markdown/markdown.go`
- `internal/markdown/markdown_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: lint 6.4s, test 48s, docs 1.4s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
