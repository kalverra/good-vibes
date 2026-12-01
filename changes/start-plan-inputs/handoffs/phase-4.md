# Phase 4: Phase 4: Shrink the characterization test

## Done

### Task 6: Cut `TestStartPlanCharacterization` to "the preview prints the plan": keep each case's `--print` text and one check that the preview's `Start.Default()` matches it, and drop the per-choice matrix for every case a `PrepareStart` test covers.

- Cut `TestStartPlanCharacterization` from 1,120 to 549 lines. Each case keeps only its name, TOML, design, args, and
  exact `--print` text.
- Dropped the per-choice matrix and the per-case style, profile, roles, roster, final, and teams expectations. Every
  case has a named `PrepareStart` case that now owns them.
- Added one check, `assertPreviewMatchesPrint`, that reads the style, worker, reviewers, and roster length out of the
  printed text and compares them to the preview hook's `Start.Default()`. The roster is filled from the preview brief's
  phases, the same way the print path fills it.

## Deviations

### Task 6

- A profile hides the `style` line in `--print`. For those cases the preview check falls back to
  `tui.StyleOrchestrated`, the style every case's base config sets.

## Open issues

None.

## Next-phase notes

### Task 6

- The `PrepareStart` table is the only place that pins start choices, default roles, rosters, finals, teams, and
  warnings. Add new start coverage there, not in the CLI characterization test.
- The CLI test now pins printed text plus preview agreement. If `--print` wording changes, only `wantPrint` and the
  `printedPlan` parser need updating.

## Files touched

- `internal/cli/start_plan_characterization_test.go`

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: lint 2.2s, test 23.6s, tidy 0s; skipped: markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
