# Task 8 handoff

## Done

- Added `own_map` to `config.DocType`, defaulted it on `decision`, and documented it in the generated config key table and the doc types section of `docs/reference/config.md`.
- Added `Scan.Types`, `docs.Map`, `Scan.Maps`, and the per-type map at `<dir>/llms.txt`. `Scan.LLMSTxt` stays the main map, which now holds one `[Decision map](decisions/llms.txt)` link in place of the ADR list.
- `Tree.WriteIndex` writes every map and prints each path; `Tree.StaleIndexes` replaces `IndexOutdated` and returns every stale or missing generated file relative to the project root. `check` reports one `index` warning per stale map and still stays silent when the main map is missing.
- Regenerated `docs/llms.txt` and the new `docs/decisions/llms.txt`, and updated "The map" in `docs/concepts/living-docs.md`, the `docs index` paragraph in `docs/reference/commands.md`, both copies of the `docs` skill and its golden file, and **ADR map** in `GLOSSARY.md`.
- Added tests for main and own maps, ADR-only changes, missing maps, the check warning, the CLI output, and the decision default.

## Deviations

- A type with `own_map` but no docs gets no map. It has nothing to move out of the main map, and a fresh project avoids an empty `docs/decisions/llms.txt`.
- Stale-map warnings name the project-relative path, such as `docs/decisions/llms.txt`, following the two-`llms.txt` risk note rather than the shorter `decisions/llms.txt` example in the design prose.

## Open issues

- None.

## Next-phase notes

- `docs index` now writes `docs/llms.txt` plus `docs/decisions/llms.txt` in this repo. Phase 5's budget defaults do not change either map beyond summaries and titles.
- `doc-review` should read the main map and the ADR map; the main map links the second, so the gap is visible.
- `Scan.Types` is set by `Tree.Scan`. A `Scan` built directly in a test without types renders only the main map, which keeps the existing golden output stable.
