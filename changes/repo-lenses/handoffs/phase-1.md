# Phase 1: Phase 1: Declare lenses and scaffold their sections

## Done

### Task 1: Add `[lenses.<name>]` to config with validation, add `internal/lens` with `Load` and `For`, and test both. Docs: add the `lenses` keys and a "Lenses" section to `docs/reference/config.md`, and a commented example to the embedded `config.toml` and its golden.

- Added `[lenses.<name>]` to config as `title`, `guidance`, and `stages`, with `stages` defaulting to all three and
  validation for the name, title, guidance, stage names, and built-in heading collisions.
- Added `internal/lens` with `Load`, which reads and sorts guidance files and drops front matter, and `For`, which
  filters lenses by stage.
- `Load` rejects a missing file, an empty body, and a body containing `-->`, and resolves project-relative, `~/`, and
  absolute guidance paths.
- Added tests for config loading, defaults, validation, loader errors, ordering, and stage filtering.
- Documented the keys and added a "Lenses" section in `docs/reference/config.md`, added a commented example to the
  starter `config.toml`, regenerated the key table, and added `lenses` to this repo's config-key vocabulary.

### Task 2: Render proposal-stage lenses in `propose` and design-stage lenses in `design` through `templates.Data.Lenses`, with golden tests for no lenses and two lenses. Docs: describe lens sections in `docs/reference/change-files.md`, add one line to the embedded `propose` and `design` skills telling the agent to fill every lens section from its comment, and add the "Lens" term to `GLOSSARY.md`.

- `templates.Data` gains `Lenses []templates.LensSection` (`Title`, `Guidance`), and the embedded `proposal.md` renders
  proposal lenses after `## Decision` while `design.md` renders design lenses after `## Risks` and before `## TODO`.
- `propose` and `design` load lenses with `lens.Load` from the project dir and pass the stage-filtered, name-ordered
  list, stopping before any write when the load fails.
- Added scaffold goldens in `internal/templates/testdata` for the proposal and design with no lenses and with two, and a
  CLI test proving each command gets only its stage's lenses in name order and that the lens sections leave the TODO
  grammar valid.
- Documented lens sections in `docs/reference/change-files.md`, added a fill-the-lens-sections line to the embedded
  `propose` and `design` skills, and added the "Lens" term to `GLOSSARY.md`.

## Deviations

None.

## Open issues

### Task 1

- No production code imports `internal/lens` yet; scaffold, check, and review wiring land in later phases.
- Guidance paths may point outside the project through `~/` or an absolute path. That is intentional for user-shared
  guidance, but later phases should keep the same rule when they render or check it.

### Task 2

- `design` loads lenses only in the scaffold branch. Confirming an existing design still succeeds when a guidance file
  is broken, so the phase 2 `check` finding stays the one place that reports it.
- The goldens pin the scaffold shape, so any later template edit must regenerate them with
  `go test ./internal/templates/ -run TestScaffoldGoldens -update-golden`.

## Next-phase notes

### Task 1

- Use `lens.Load(projectDir, cfg)` once per command or run, and stop before writing if it fails.
- `lens.For(lenses, lens.StageProposal)` and `lens.For(lenses, lens.StageDesign)` feed `templates.Data.Lenses`; keep the
  no-lens output byte-identical so the existing goldens stay green.
- Config already fills an omitted `stages` list, and `LensConfig.StagesOrDefault` repeats the default for callers that
  build a `config.Config` directly.

### Task 2

- Phase 2 reads lens sections back off the documents; headings are exactly the lens `title`, and `lens.Load` already
  guarantees no title collides with a built-in section or holds `-->`.
- `lensSections` in `internal/cli/change_cmds.go` is the one conversion from loaded lenses to template data. Reuse the
  loader directly in `check` rather than copying its rules.
- The no-lens output is byte-identical to the pre-change templates; the CLI and template goldens both prove it.

## Files touched

- `GLOSSARY.md`
- `docs/reference/change-files.md`
- `docs/reference/config.md`
- `good-vibes.toml`
- `internal/change/closeout.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/lens/lens.go`
- `internal/lens/lens_test.go`
- `internal/templates/files/config.toml`
- `internal/templates/files/design.md`
- `internal/templates/files/proposal.md`
- `internal/templates/files/skills/design/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/golden_test.go`
- `internal/templates/templates.go`
- `internal/templates/testdata/design-lenses.golden.md`
- `internal/templates/testdata/design.golden.md`
- `internal/templates/testdata/proposal-lenses.golden.md`
- `internal/templates/testdata/proposal.golden.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint reused, test reused, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
