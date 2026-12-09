# Phase 1: Phase 1: Cut and shorten the glossary

## Done

### Task 1: Remove the twelve code-only terms from `GLOSSARY.md` (Turn guard, May-touch policy…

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

### Task 2: Shorten every remaining glossary definition to at most three sentences plus its…

- Cut every surviving definition to three sentences or fewer, longest first. Conflict forecast, Hold, Follow-up,
  Managed copy, Blocker, Gate, Fence check, and Base sync lost the most.
- `GLOSSARY.md` is 2,940 words, down from 4,265, and still holds 87 terms.
- Kept every heading, every `_Avoid:_` line, and the intro's rule about adding and removing terms. Only the definition
  prose changed.
- Dropped config fallbacks, file layouts, lock rules, and edge cases. The owning concept and reference docs or the code
  comments still state those facts.

## Deviations

### Task 1

None. No cut term was in use by name in `docs/`, `README.md`, `ARCHITECTURE.md`, or `.agents/skills`, so none was kept.

## Open issues

### Task 1

- `docs/reference/run-state.md` uses "in-flight" three times as a lowercase adjective ("open in-flight turns"), and
  `good-vibes.toml` uses "whole-run test" in the `test-runs` comment. Both explain the phrase in place and neither names
  the glossary term. No anchor points at either cut heading.
- `GLOSSARY.md` is 4,265 words. Task 2's shortening brings it under 3,000; this task was deliberately limited to the
  twelve cuts.
- `docs lint` still warns that `ARCHITECTURE.md` has 907 prose words over its 700 cap. Task 2 trims it.
- The gate's lint failure came from a newer `golangci-lint` that now flags the project file modes in `internal/fsx`.
  The directives record the intent; if the team prefers config-level exclusions, move them there.

### Task 2

- A few definitions gave up a clause that told them from a neighbor term: Follow-up no longer says it is not a blocking
  finding, and ADR no longer names its area folder. `Area`, the concepts, and the reference docs still state both. A
  reviewer should confirm no planner fact now lives nowhere.
- `docs lint` still warns that `ARCHITECTURE.md` has 907 prose words over its 700 cap. Phase 2's first task trims it.
- `rumdl` reflowed several paragraphs to the 120-column width. No words changed.

## Next-phase notes

### Task 1

- Headings and `_Avoid:_` lines of every surviving term are untouched. Start the shortening pass from the longest
  entries the design lists, and leave the `_Avoid:_` lines and heading text as they are.

### Task 2

- Glossary headings are stable, so links from `ARCHITECTURE.md`, the living docs, and ADRs still resolve.
- No glossary work remains. Phase 2 can start from the untouched `ARCHITECTURE.md`.

## Files touched

- `GLOSSARY.md`
- `docs/decisions/docs/cross-file-anchors.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/fsx/fsx.go`
- `internal/orchestrate/checkpoint.go`
- `internal/orchestrate/rollup.go`
- `internal/orchestrate/roster.go`
- `internal/orchestrate/turn.go`
- `internal/runview/runview.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 300ms, markdown 100ms; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 3; verify failures: 1
