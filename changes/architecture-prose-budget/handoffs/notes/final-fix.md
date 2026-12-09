# Final fix

## Commit

docs: Add max_prose_words to budget sentence

The high-level doc budget sentence still listed only `max_prose_lines` and `diagram_sections`, so it contradicted the
new word cap described a few lines above it. Both the docgen source and the defaults comment now name all three caps,
and the generated references were rebuilt.

## What changed

- `internal/docs/docgen.go`: the "high-level docs use their own ..." sentence now reads
  `max_prose_lines`, `max_prose_words`, and `diagram_sections`.
- `internal/config/defaults.toml`: the same sentence in the `doc-types` comment matches, wrapped at the 120-column
  limit.
- `docs/reference/config.md` and `docs/reference/doc-front-matter.md`: regenerated with a non-fast
  `good-vibes fix --no-checks`, so both carry the new wording.

## Checks

- `good-vibes fix --no-checks` (through `verify --exec`): pass, references regenerated.
- `good-vibes docs lint` (through `verify --exec`): pass, 0 errors. The 907-word `ARCHITECTURE.md` warning stays until
  `trim-high-level-docs` lands, as the design and phase handoffs note.
- `good-vibes docs generate --check`, `docs names`, `docs fences`: pass.
- `go test -short ./...`: pass.
