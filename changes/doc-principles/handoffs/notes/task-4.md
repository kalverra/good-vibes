# Task 4 handoff

## Done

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

## Deviations

- The design said `markdown.Fences` "already skips generated regions". It returns those fences with `Generated` set, so
  the rule skips them explicitly. The Approach bullet now says so.

## Open issues

- The budget messages tell a writer to "add a budget override with a reason", but the override lands in task 5. Until
  then the hint names a front matter block that does not exist.
- The line count includes both generated-region markers. That follows the design ("minus the lines inside generated
  region bodies"), but a phase 5 measurement made with a different rule would differ by two lines per region.
- Every default is still off. The generated config table rows say `0` and `[]`; phase 5 must change the Default cell when
  the shipped defaults become non-zero.

## Next-phase notes

- `lintBudgets` already computes written lines and, when a span cap is set, the span count. Task 5 can pass the front
  matter override into it and reuse those measurements for the stale-override check.
- `markdown.Fences` marks a fence in a generated region with `Fence.Generated` instead of dropping it. Any later fence
  rule must skip that flag itself.
- `fenceAllowed` compares without case and trims each configured language; keep that behaviour when `extra_fences` joins
  the check.
