# Task 1 notes

## Done

- Added `[lenses.<name>]` to config as `title`, `guidance`, and `stages`, with `stages` defaulting to all three and
  validation for the name, title, guidance, stage names, and built-in heading collisions.
- Added `internal/lens` with `Load`, which reads and sorts guidance files and drops front matter, and `For`, which
  filters lenses by stage.
- `Load` rejects a missing file, an empty body, and a body containing `-->`, and resolves project-relative, `~/`, and
  absolute guidance paths.
- Added tests for config loading, defaults, validation, loader errors, ordering, and stage filtering.
- Documented the keys and added a "Lenses" section in `docs/reference/config.md`, added a commented example to the
  starter `config.toml`, regenerated the key table, and added `lenses` to this repo's config-key vocabulary.

## Deviations

None.

## Open issues

- No production code imports `internal/lens` yet; scaffold, check, and review wiring land in later phases.
- Guidance paths may point outside the project through `~/` or an absolute path. That is intentional for user-shared
  guidance, but later phases should keep the same rule when they render or check it.

## Next-phase notes

- Use `lens.Load(projectDir, cfg)` once per command or run, and stop before writing if it fails.
- `lens.For(lenses, lens.StageProposal)` and `lens.For(lenses, lens.StageDesign)` feed `templates.Data.Lenses`; keep the
  no-lens output byte-identical so the existing goldens stay green.
- Config already fills an omitted `stages` list, and `LensConfig.StagesOrDefault` repeats the default for callers that
  build a `config.Config` directly.

## Commit

Add lens config and loader

Repos need a way to add their own sections and reviewer guidance. This adds the typed config table with validation and a
loader that reads guidance files so later phases can scaffold, check, and review from one source.
