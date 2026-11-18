# Task 3 notes

## Done

- Updated `Living docs` in `GLOSSARY.md` to include `README.md` alongside `ARCHITECTURE.md` and `GLOSSARY.md`.
- Updated `docs/concepts/living-docs.md` to document `README.md` as a guarded high-level doc (`guard = "file"`, no `template`, optional YAML front matter, Diátaxis front door and inverted-pyramid rules) and clarify that front-matter-free high-level docs skip front-matter checks and `llms.txt` / `docs list`.
- Updated `docs/reference/doc-front-matter.md` (`High-level docs`) to document `README.md`, optional YAML front matter on high-level docs, which lint/index rules are skipped vs. run when front matter is omitted, and the README principles.
- Updated `docs/reference/change-files.md` (`amends`) to include `readme` in the default `[docs.high_level.<name>]` list (`guard = "file"`).
- Updated `docs/reference/config.md` (`High-level docs`) to document `[docs.high_level.readme]`, empty `template` skipping `init`, and optional YAML front matter on high-level docs.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 1 documentation is complete and `good-vibes docs lint` / `good-vibes check --fast` pass.
- Phase 2 can proceed with auditing and rewriting `README.md` under `amends: [readme]`.
