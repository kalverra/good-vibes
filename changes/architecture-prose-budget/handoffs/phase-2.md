# Phase 2: Phase 2: Lower the architecture defaults

## Done

### Task 3: Set the embedded architecture default to `max_prose_lines = 12` and…

- Set the live `[docs.high_level.architecture]` table to `max_prose_lines = 12` and `max_prose_words = 700`, with a
  comment saying the doc is a map, not an essay. The commented example now matches at 12.
- Added both caps to the guidance comment at the top of `internal/templates/files/architecture.md`, including the
  "raise the caps in config only with a reason" line.
- Added `TestArchitectureTemplateFitsTheEmbeddedProseCaps`: it renders the architecture template, writes it to a temp
  project, loads the embedded defaults, lints the doc as changed, and asserts no `prose` finding. `TestLoadDefaults` now
  asserts 12 lines and 700 words.
- Ran `good-vibes fix --no-checks`, which regenerated `docs/reference/config.md` and
  `docs/reference/doc-front-matter.md`; the architecture example now shows 12 and 700.
- `good-vibes docs lint` reports 0 errors, and `go test -short ./...` passes.

## Deviations

### Task 3

- None.

## Open issues

### Task 3

- This repo's `ARCHITECTURE.md` is 907 prose words, so `good-vibes docs lint` still warns `prose: doc has 907 prose
  words, max 700` against the new default. The task's "confirm this repo's ARCHITECTURE.md passes" cannot hold until
  `trim-high-level-docs` lands; that change depends on this one and cuts the doc to under 550 words while setting this
  repo's cap to 10. `docs lint` exits 0 today because the unchanged doc is an existing-doc warning, but `--all` shows it.
- This repo's `good-vibes.toml` still overrides `max_prose_lines = 25`. The trim change owns lowering it to 10.

## Next-phase notes

### Task 3

- No further plumbing is needed. The defaults, template, rule text, and generated references all agree at 12 lines and
  700 words.
- Fresh init coverage comes from both the new template test and the existing `TestInitCreatesProject`, which runs
  `docs lint --all` and expects `ok` on a new repo.
- `gv-fix` skips generation; the references were regenerated with a non-fast `fix`, and `rumdl` re-wrapped one paragraph
  in `docs/reference/doc-front-matter.md` afterward.

## Files touched

- `docs/reference/config.md`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/templates/files/architecture.md`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix 200ms, lint reused, markdown reused, changed: docs/reference/doc-front-matter.md, test 27.5s, tidy 0s, docs 200ms; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
