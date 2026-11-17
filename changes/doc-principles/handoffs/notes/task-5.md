# Task 5 handoff

## Done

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

## Deviations

- The design does not say what an absent cap and a `0` cap mean in an override. The caps are `*int`: an absent key keeps
  the type's cap, and `0` lifts it for that doc. The front matter reference documents both.
- The design only names a blank reason for `budget-override`. The rule also rejects a negative cap and a blank
  `extra_fences` entry, matching what `config.Load` already rejects on a type table.

## Open issues

- An override on a high-level doc is decoded and then ignored: high-level docs never run the type budget, so nothing reads
  it. It is silent, unlike the stale case on a docs-tree type.
- A doc that fails even its override still gets the "or add a budget override with a reason" hint. The wording is pinned
  by task 4 tests and the design's messages, so it did not change.
- `budget-override` has no config toggle. It follows `docs.lint.changed` and `docs.lint.existing` like every other rule.

## Next-phase notes

- Phase 5 only edits the type numbers. Override numbers in the docs examples are illustrative, not repo state.
- `limitsFor(docType, override)` is the single merge point. A later budget rule should read its limits there rather than
  take the type struct.
- `measureBudget` always counts spans and fences now, even with no cap set. The cost is one linear pass over the body.
