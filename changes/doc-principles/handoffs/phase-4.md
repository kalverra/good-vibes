# Phase 4: Phase 4: Split the ADR map

## Done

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

## Deviations

### Task 8

- A type with `own_map` but no docs gets no map. It has nothing to move out of the main map, and a fresh project avoids an empty `docs/decisions/llms.txt`.
- Stale-map warnings name the project-relative path, such as `docs/decisions/llms.txt`, following the two-`llms.txt` risk note rather than the shorter `decisions/llms.txt` example in the design prose.

## Open issues

### Task 8

- None.

### Task 9

- None.

## Next-phase notes

### Task 8

- `docs index` now writes `docs/llms.txt` plus `docs/decisions/llms.txt` in this repo. Phase 5's budget defaults do not change either map beyond summaries and titles.
- `doc-review` should read the main map and the ADR map; the main map links the second, so the gap is visible.
- `Scan.Types` is set by `Tree.Scan`. A `Scan` built directly in a test without types renders only the main map, which keeps the existing golden output stable.

### Task 9

- The run test depends on the default `decision` type keeping `own_map = true`; if phase 5 changes the doc type defaults, keep the decision type split so the test still exercises the ADR map link.
- Phase 5's principle table can point to the same override rule in the final reviewer prompt and "Doc impact".

## Files touched

- `.agents/skills/docs/SKILL.md`
- `GLOSSARY.md`
- `docs/concepts/living-docs.md`
- `docs/decisions/llms.txt`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/docs_cmds.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/docs_test.go`
- `internal/docs/index.go`
- `internal/docs/tree.go`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/run_test.go`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-8, task-9
- Verify: verify passed: lint 2.8s, test 44s, docs 1.1s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
