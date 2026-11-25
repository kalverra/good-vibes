# Phase 1: Phase 1: Declare areas and carry them into ADRs

## Done

### Task 1: Add `[docs.areas.<name>]` with `summary` to config (validated, with the key table and defaults updated), add decision-only `area` and `replaces` to doc front matter, and lint them: area declared, replaces resolves to a decision and is not self. A repo with no declared areas runs none of these checks. Docs: `reference/config.md` key table, `reference/doc-front-matter.md` fields and lint rules.

- Added `[docs.areas.<name>]` with a validated `summary` to the docs config, plus `AreaNames` and `ValidAreaName` helpers.
- Added the decision-only `area` and `replaces` keys to doc front matter.
- Added lint rules: a declared area is required when areas exist, an area must be declared, `replaces` ids must resolve
  to another decision doc, and neither key is allowed on a living doc. No declared areas skips all of them.
- Updated the config defaults and key table generator, and documented the config table, front matter fields, and lint
  rules. The config reference budget rose from 900 to 930 lines for the new section.
- Added config validation tests and a lint table test covering the declared, missing, undeclared, non-decision, unknown,
  self, and disabled cases.

### Task 2: Add `area` and `replaces` to the proposal, with `propose --area` and `--replaces`, `check` rules for both, and a close that copies them into the ADR (`replaces` as ADR ids) and fails with an `area` check, skippable by `--force`, when areas are declared and the proposal has none. Update the proposal template and the `propose` and `close` skills, then refresh the repo's installed skills with `good-vibes update`. Docs: `reference/change-files.md` proposal fields, `reference/commands.md` propose flags and close checks.

- Added proposal `area` and `replaces`, scaffolded by `propose --area` and `--replaces` and written by the proposal
  template.
- `check` now fails an active proposal with no declared area, an undeclared area, or a broken `replaces` entry (invalid
  slug, duplicate, itself, or no ADR in the decisions folder).
- Close copies `area` unchanged and `replaces` as `adr-<slug>` ids into the ADR, and adds a forceable `area` check when
  the repo declares areas and the proposal has none.
- Updated the proposal and close skills, ran `good-vibes update` to refresh `.agents/skills`, and documented the new
  proposal fields and the `propose` and close behavior.

## Deviations

None.

## Open issues

### Task 1

- This repo still declares no areas, so the new lint rules are dormant until Phase 4.
- Area summaries are validated at config load (non-empty, one line, no fence, within `docs.lint.summary_max`); the docs
  lint pass has no separate config finding for them.

### Task 2

- This repo still declares no areas, so the close `area` check stays dormant until Phase 4.
- The proposal `replaces` check only proves an ADR exists. Doc lint still proves the target is a decision doc and is not
  the same doc.

## Next-phase notes

### Task 1

- `config.DocsConfig.Areas` and `AreaNames()` are ready for the close and map phases.
- `docs.FrontMatter.Area` and `Replaces` are strict keys, so an ADR that carries them loads. `RenderDecision` still omits
  them until the close task fills them in.
- Lint rule names are `area` and `replaces`, with one finding per problem, so a future close check can reuse the wording.

### Task 2

- `change.DoneOptions.Areas` and `change.CheckArea` are ready for the close path. `closing.checks` now includes `area`
  as a forceable check, so `ForcedSkips` order starts with `area`.
- `renderADR` sets `docs.Decision.Area` and `docs.Decision.Replaces`; map and read-surface phases can read them from the
  scan without another close change.
- `propose` still does not print the declared areas after scaffolding. The reorganizing flow's propose hint belongs to a
  later phase.

## Files touched

- `.agents/skills/gv-close/SKILL.md`
- `.agents/skills/gv-propose/SKILL.md`
- `docs/reference/change-files.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/change/depends.go`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/change/proposal.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/closing/prepare.go`
- `internal/closing/prepare_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/areas.go`
- `internal/docs/areas_test.go`
- `internal/docs/decision.go`
- `internal/docs/doc.go`
- `internal/docs/lint.go`
- `internal/templates/files/proposal.md`
- `internal/templates/files/skills/close/SKILL.md`
- `internal/templates/files/skills/propose/SKILL.md`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 9.3s, markdown 100ms, test 1m20.4s, tidy 0s, docs 1.6s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
