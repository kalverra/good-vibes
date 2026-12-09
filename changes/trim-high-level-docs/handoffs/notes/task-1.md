# Task 1 note

## Done

- Removed all twelve code-only terms from `GLOSSARY.md`: Turn guard, May-touch policy, Whole-run test, Failure
  fingerprint, Checkpoint kind, Materialize, Time ledger, Usage rollup, Run policy, Phase state, In-flight, and Review
  plan. The term count is now 87.
- Added the missing facts to four code comments: `turnGuard` (runs on every outcome, a guard stop ends the run, a
  repaired turn warns), `checkpointKind` (the ten kinds and what a kind decides), `Run.Usage` (the one rollup with the
  unknown-cost, in-flight, and landed-lane rules), and `ReviewPlan` (the four status labels). `PhaseState` now names its
  three values.
- Checked the other seven comments named in the design; each already held its term's fact, so they were left alone.
- Every edit under `internal/` is a comment line, apart from `//nolint:gosec` directives in `internal/fsx/fsx.go` that
  silence a new lint finding on the package's deliberate 0644 and 0755 modes.
- Removed the broken link to this change's proposal from the cross-file-anchors ADR, since the change folder is
  temporary and rumdl fails on a link that points at it.

## Deviations

None. No cut term was in use by name in `docs/`, `README.md`, `ARCHITECTURE.md`, or `.agents/skills`, so none was kept.

## Open issues

- `docs/reference/run-state.md` uses "in-flight" three times as a lowercase adjective ("open in-flight turns"), and
  `good-vibes.toml` uses "whole-run test" in the `test-runs` comment. Both explain the phrase in place and neither names
  the glossary term. No anchor points at either cut heading.
- `GLOSSARY.md` is 4,265 words. Task 2's shortening brings it under 3,000; this task was deliberately limited to the
  twelve cuts.
- `docs lint` still warns that `ARCHITECTURE.md` has 907 prose words over its 700 cap. Task 2 trims it.
- The gate's lint failure came from a newer `golangci-lint` that now flags the project file modes in `internal/fsx`.
  The directives record the intent; if the team prefers config-level exclusions, move them there.

## Next-phase notes

- Headings and `_Avoid:_` lines of every surviving term are untouched. Start the shortening pass from the longest
  entries the design lists, and leave the `_Avoid:_` lines and heading text as they are.

## Commit

docs(glossary): cut twelve code-only terms

Planners never meet these words outside the code, so each definition now lives in a comment beside the type or function
that owns it. The glossary names only words a reader meets in a living doc, a skill, command output, or config.
