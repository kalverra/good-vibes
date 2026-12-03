## Done

- Added the typed-subject rule to `commitNoteGuidance`, so task and phase-fix workers learn the ten types, optional
  scope, `!`, and the `BREAKING CHANGE:` paragraph.
- Added the same rule to the `## Commit note` blocks in `internal/orchestrate/prompts/final-worker.md` and
  `internal/orchestrate/prompts/integration.md`.
- Updated the commit section of `docs/concepts/orchestrated-runs.md` to describe the worker rule, recognized-header
  normalization, the description-only 72-rune cap, and the breaking-change footer sharing the trailer block.
- Added "the Conventional Commits header and breaking-footer rules" to the doc's budget reason and raised its line cap
  from 1332 to 1365.

## Deviations

- The design did not mention the docs budget. The commit section had one line of headroom, so describing typed headers
  and breaking footers needed a raised `max_lines` override. The reason names the new material.

## Open issues

- The rule is advisory. `CheckTaskNote` and note repair still accept any subject, so a run whose workers ignore the rule
  stays untyped at the aggregate step. Phase 2's aggregation therefore depends on workers choosing to type.
- The template markdown fixer wants `{{end}}` on the final bullet line. It is kept on its own line for readability;
  `rumdl check` passes with that layout as long as a blank line precedes it.

## Next-phase notes

- Phase 2 updates this same commit section again: path classification, aggregated phase and squash types, and the
  `docs: close <slug> into ADR` default all still need prose. The budget now has room for them.
- The doc still says the `close` commit uses `Close <slug> into ADR`; change it when the typed close default lands.

## Commit

Teach workers to type their commit subjects

The header parser and breaking-footer handling landed without worker guidance, so
subjects would stay prose and aggregates could never be typed. This adds the
type, scope, and breaking-change rule to every note prompt and documents the
behavior the formatter now applies.
