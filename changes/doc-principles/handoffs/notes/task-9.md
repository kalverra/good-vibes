# Task 9 notes

## Done

- Added `TestRunFinalReviewDocsMapOmitsADRs`, a full run test that commits an ADR before the run base and proves the final reviewer's `DocsMap` holds the main map's `[Decision map](decisions/llms.txt)` link but neither the ADR title nor its path.
- Added the final reviewer line that an added or raised `budget` override is a `[Docs]` finding unless its reason holds.
- Updated "Doc impact" in `docs/concepts/living-docs.md` to say the final reviewer also treats an added or raised `budget` override as a `[Docs]` finding unless its reason holds, with a link to the override reference.
- `go test ./internal/orchestrate/` and `good-vibes docs lint` pass.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- The run test depends on the default `decision` type keeping `own_map = true`; if phase 5 changes the doc type defaults, keep the decision type split so the test still exercises the ADR map link.
- Phase 5's principle table can point to the same override rule in the final reviewer prompt and "Doc impact".
