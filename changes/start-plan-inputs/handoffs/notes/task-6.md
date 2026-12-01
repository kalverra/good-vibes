# Task 6: The preview prints the plan

## Done

- Cut `TestStartPlanCharacterization` from 1,120 to 549 lines. Each case keeps only its name, TOML, design, args, and
  exact `--print` text.
- Dropped the per-choice matrix and the per-case style, profile, roles, roster, final, and teams expectations. Every
  case has a named `PrepareStart` case that now owns them.
- Added one check, `assertPreviewMatchesPrint`, that reads the style, worker, reviewers, and roster length out of the
  printed text and compares them to the preview hook's `Start.Default()`. The roster is filled from the preview brief's
  phases, the same way the print path fills it.

## Deviations

- A profile hides the `style` line in `--print`. For those cases the preview check falls back to
  `tui.StyleOrchestrated`, the style every case's base config sets.

## Open issues

None.

## Next-phase notes

- The `PrepareStart` table is the only place that pins start choices, default roles, rosters, finals, teams, and
  warnings. Add new start coverage there, not in the CLI characterization test.
- The CLI test now pins printed text plus preview agreement. If `--print` wording changes, only `wantPrint` and the
  `printedPlan` parser need updating.

## Commit

Shrink the start plan characterization test

The per-choice matrix moved to `PrepareStart`'s plain-value cases, so the CLI test now pins only the printed plan. One
helper parses that text and checks the preview opens on the same style, worker, reviewers, and roster.
