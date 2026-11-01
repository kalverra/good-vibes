# Phase 1: Config and corpus

## Done

- Added `rumdl.toml`: 120-column lines, `MD013` reflow in normalize mode, and `MD025` told to ignore the front-matter
  `title`. Every other rule keeps rumdl's default.
- Ignored `.rumdl_cache/`, which rumdl writes next to the config.
- Pinned `rumdl = "0.3.1"` in `mise.toml` so local runs and CI match. Other tools stay on `latest`.
- Ran `rumdl fmt .`. 329 issues in 57 files were fixed; `rumdl check .` now reports no issues in 66 files.
- The bare fence in `README.md` is now `text`.
- `go test ./...` passes.

## Deviations

- Reflow splits any list item longer than 120 columns across two lines, and `ParseTodo` reads one task per line. A long
  design task would be silently shortened to its first line. The design now records the one-line task rule, and Phase 2
  puts it in the design skill.
- MD040 was auto-fixed by rumdl (`text`), so no manual fence edit was needed.

## Open issues

- The corpus pass reformatted Markdown that already had uncommitted close-out work. Only markdown bytes changed; no Go
  code was touched.
- If `changes/archive/` is restored, its old artifacts will fail `MD071` and `MD013`. The pass covered the tree as it
  stands.

## Files touched

- `rumdl.toml`, `.gitignore`, `mise.toml`
- `README.md`, `AGENTS.md`, `.agents/skills/**`
- `docs/**` (reflow and front-matter spacing only)
- `internal/templates/files/**`, `internal/templates/testdata/golden/**` (reflow only; the golden contents still match)
- `changes/markdown-lint/design.md`

## Next-phase notes

- `frontmatter.Join` is the only writer that emits front matter outside the templates. Give it the blank line and
  `RenderDecision` follows.
- The goldens were reflowed by hand through `rumdl fmt`, and the template test still passes. Regenerate them after the
  template edits in Phase 2 with `go test ./internal/templates -update`.
