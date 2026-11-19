# Close-out

## Consequences

- **Easier:** Structural doc bloat surfaces automatically via `covers-overlap` and `root-doc` warnings, and agents share one rule for splitting local invariants (code comments), contracts (living docs), and historical trade-offs (ADRs).
- **Harder:** Intentional concept-and-reference pairs that cover the same package must link to each other via `related` to avoid `covers-overlap` warnings, and skill updates must still be mirrored between embedded templates and `.agents/skills/`.
- **Revisit:** Consider promoting `covers_overlap` or `root_docs` from `warn` to `error` once existing repos clean up legacy overlaps, and consider whether `root-doc` should scan non-`docs/` subdirectories if stray manuals move deeper.

## Alternatives considered

- **Tightening default `max_lines` caps:** Rejected because smaller caps push agents to split one verbose doc into several smaller ones or add `budget` overrides without removing duplication.
- **Warning on every cross-type `covers` overlap unconditionally:** Rejected because a `concept` doc and a `reference` doc covering the same package is valid Diátaxis when they cross-link and keep separate lanes.
- **LLM-based conciseness linting in `good-vibes check`:** Rejected because `check` must stay fast, offline, and deterministic.
- **Shipping only a pruning skill without lint signals or writing rules:** Rejected because duplication would continue to accumulate on every change between pruning passes.

## Implementation notes

- `tools/docgen` scrapes uncommented keys under `[docs.lint]` in `internal/config/defaults.toml` and rejects duplicate `docgen:keys` rows, so `covers_overlap`, `root_docs`, and `root_doc_ignore` live as uncommented defaults rather than `docgen:keys` entries.
- `templates.SkillNames()` previously sorted embedded paths (`"skills/docs-prune/SKILL.md"` sorted before `"skills/docs/SKILL.md"` because `'-'` precedes `'/'`), so it now sorts extracted skill names directly.
- Tests that place fixture markdown files at a mock project root (such as `TestLintNamePaths`) will trigger `root-doc` findings unless `RootDocs` is set to `"off"` or the file is placed under `docs/`.
- `good-vibes docs lint --all` still reports two pre-existing same-type `covers-overlap` warnings in this repo (`docs/concepts/orchestrated-runs.md` vs `docs/concepts/implement-sessions.md` on `internal/tui`, and `docs/reference/config.md` vs `docs/reference/commands.md` on `tools/docgen`).

## Follow-ups

- Resolve the two pre-existing same-type `covers-overlap` warnings in this repo (`internal/tui` across `orchestrated-runs.md` and `implement-sessions.md`; `tools/docgen` across `config.md` and `commands.md`) by narrowing `covers` globs or consolidating shared facts.
- Run `gv-docs-prune` on `docs/concepts/orchestrated-runs.md` to shrink it and retire its `budget` override.
