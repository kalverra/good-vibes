# Task 2 notes

## Done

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

- `design` loads lenses only in the scaffold branch. Confirming an existing design still succeeds when a guidance file
  is broken, so the phase 2 `check` finding stays the one place that reports it.
- The goldens pin the scaffold shape, so any later template edit must regenerate them with
  `go test ./internal/templates/ -run TestScaffoldGoldens -update-golden`.

## Next-phase notes

- Phase 2 reads lens sections back off the documents; headings are exactly the lens `title`, and `lens.Load` already
  guarantees no title collides with a built-in section or holds `-->`.
- `lensSections` in `internal/cli/change_cmds.go` is the one conversion from loaded lenses to template data. Reuse the
  loader directly in `check` rather than copying its rules.
- The no-lens output is byte-identical to the pre-change templates; the CLI and template goldens both prove it.

## Commit

Render configured lens sections in scaffolds

Repos need their own proposal and design sections, not only the built-in ones. This feeds loaded lenses into the
proposal and design scaffolds through one template field, keeping the no-lens output byte-identical so existing projects
see no change.
