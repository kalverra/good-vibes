## Done

- Step 1 of the configure skill now edits `good-vibes.toml` when it exists and otherwise writes
  `good-vibes.local.toml` without creating the project file.
- The skill's flowchart and final report name the file that was chosen and written.
- Refreshed `.agents/skills/gv-configure/SKILL.md` with `good-vibes update`, so `good-vibes check` reports no managed
  drift.
- Regenerated `docs/reference/commands.md` so its generated region matches the `--print` text from Task 3.

## Deviations

- Regenerating `docs/reference/commands.md` was outside the task text. Task 3 changed the `--print` description in
  `internal/cli/reference.go` but left the generated doc stale, and `good-vibes check` failed on it before this task's
  changes.

## Open issues

- The skill is still only guidance: nothing in code prevents an agent from creating `good-vibes.toml` in an un-adopted
  repo. The manual run in `panoptikon` is the check for that.

## Next-phase notes

- The last TODO task is done; this phase is ready to close.
- The managed copy's stamp now reads `dev` because `update` ran from a checkout build, which `check` treats as current.

## Commit

feat(configure): use local config when un-adopted

The configure skill told every repo to edit good-vibes.toml, so an un-adopted repo either created a committed file or had
nowhere to put checks. It now writes good-vibes.local.toml when the project file is absent, which lets the checks gate
pass without adopting the repo.
