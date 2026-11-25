# Task 7

## Done

- Added the embedded `areas` skill at `internal/templates/files/skills/areas/SKILL.md`. It walks the status, proposal,
  config edit, `docs area set` / `docs area rename`, hand-set `replaces`, and `docs index` / `docs lint` flow.
- `init` and `update` install it through the existing `templates.SkillNames` walk. A test runs both and checks the
  installed bytes; another checks the skill is listed and names both area commands.
- Refreshed the repo's own installed skills with the local binary: `.agents/skills/gv-areas/SKILL.md` now exists and
  matches the embedded copy.
- Added `docs/guides/reorganize-adr-areas.md` for when the area list needs work and how to run the flow, and registered
  it in `docs/llms.txt` with `docs index`.
- Added `gv-areas` to the skill lists in `docs/guides/agent-access.md` and `docs/reference/commands.md`.

## Deviations

- The task named only the new guide and `agent-access.md`, but `docs/reference/commands.md` prints the valid `guide`
  names and the installed skill set. I added `areas` there too so the reference matches the binary.
- The new guide does not list `internal/templates/files/skills/areas` in `covers`, because the same-type `covers` entry
  overlaps `agent-access.md`'s skills folder. The guide points at the skill in prose instead.
- `docs index` rewrote `docs/llms.txt` and `docs/decisions/llms.txt`. The decisions map is still the flat map because
  this repo declares no areas yet; Phase 4 backfills that.

## Open issues

- The repo still declares no `[docs.areas.<name>]` tables, so every ADR is unsorted and the decisions map is flat until
  the backfill step lands. `docs area` currently reports the whole decision folder as unsorted.
- The `.agents/skills` copies are written by `update`, not by hand. A later edit to the embedded skill needs another
  `good-vibes update` to reach the repo copy.

## Next-phase notes

- The skill test lives in `TestAreasSkillWalksReorganizeFlow` in `internal/templates/templates_test.go`; the install test
  is `TestInitAndUpdateInstallAreasSkill` in `internal/cli/update_test.go`.
- `TestSkillsInstallWritesStubs` now expects nine embedded skills. Any future skill makes that count stale.
- The guide's config example is `[docs.areas.herdr]`, the smallest useful table. It mirrors the shape in
  `docs/reference/config.md#adr-areas` without repeating the key table.

## Commit

Add the embedded areas skill and its guide

Agents need one inspected flow for sorting ADRs into areas, rather than ad-hoc edits to the config and every front
matter file. The skill carries that flow into every initialized repo, and the guide explains when a person should run it.
