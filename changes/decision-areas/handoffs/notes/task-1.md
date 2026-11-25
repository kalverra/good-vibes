# Task 1 notes

## Done

- Added `[docs.areas.<name>]` with a validated `summary` to the docs config, plus `AreaNames` and `ValidAreaName` helpers.
- Added the decision-only `area` and `replaces` keys to doc front matter.
- Added lint rules: a declared area is required when areas exist, an area must be declared, `replaces` ids must resolve
  to another decision doc, and neither key is allowed on a living doc. No declared areas skips all of them.
- Updated the config defaults and key table generator, and documented the config table, front matter fields, and lint
  rules. The config reference budget rose from 900 to 930 lines for the new section.
- Added config validation tests and a lint table test covering the declared, missing, undeclared, non-decision, unknown,
  self, and disabled cases.

## Deviations

None.

## Open issues

- This repo still declares no areas, so the new lint rules are dormant until Phase 4.
- Area summaries are validated at config load (non-empty, one line, no fence, within `docs.lint.summary_max`); the docs
  lint pass has no separate config finding for them.

## Next-phase notes

- `config.DocsConfig.Areas` and `AreaNames()` are ready for the close and map phases.
- `docs.FrontMatter.Area` and `Replaces` are strict keys, so an ADR that carries them loads. `RenderDecision` still omits
  them until the close task fills them in.
- Lint rule names are `area` and `replaces`, with one finding per problem, so a future close check can reuse the wording.

## Commit

Add ADR areas to config and front matter

The next phase carries an area and replacement list from a proposal into its ADR, so the binary must first accept and
check those facts on decision docs. A repo with no declared areas keeps today's behavior.
