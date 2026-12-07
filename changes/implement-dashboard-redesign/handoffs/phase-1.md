# Phase 1: Phase 1: Expose parsed review findings in runview

## Done

### Task 1: Extend `runview.Review` with `Findings []string` and `runview.View` with…

- Added `Review.Findings []string`, filled from the verdict's parsed issues, so callers keep the finding text as the
  reviewer wrote it (bracketed category intact) while `Issues int` still counts them.
- Added `ReviewFinding{Reviewer, Text}` and `View.OpenFindings`, populated from the newest review turn of a started
  final gate or, failing that, the first active phase whose newest turn has findings.
- Added `reviewIndex.roundVerdicts`, which finds the newest matching verdict, derives its review-turn stem, and parses
  every sibling file in that turn. An approving reviewer written later in the same turn no longer hides another
  reviewer's findings.
- Unit tests cover single-reviewer findings, a mixed reviewer set (approve written after a changes verdict), a clean
  round clearing the list, final-gate findings, and the fixture's `Review.Findings` text.

## Deviations

### Task 1

- The active phase is chosen as the first phase in design order whose state is active and whose newest turn has
  findings. In a parallel group with two rejecting lanes, only the first lane's findings are exposed. The design says
  "the active phase's" (singular), so this follows it; a merged multi-lane list would need a later change.
- Final-gate findings are read from the verdict files, per the design, so a gate-owned high-level doc finding saved only
  in `run.Gate.Findings` does not appear until a reviewer writes it into a verdict.

## Open issues

### Task 1

- `OpenFindings` is not part of the `internal/feed` wire format. That stays intentional until a feed caller needs it.
- The live dashboard still reads `runView.Review`; it will switch to `OpenFindings` in Phase 2.

## Next-phase notes

### Task 1

- Render `OpenFindings` directly. Each entry is one row: `Text` may start with a bracketed category such as
  `[Correctness]` or `[Docs]`, and `Reviewer` names the role that raised it.
- The list is empty once the newest turn approves and while a run is done, so a `REVIEW ISSUES` section can render
  conditionally with no extra state.
- `roundVerdicts` is unexported. Phase 2 needs no new runview API beyond `OpenFindings`.

## Files touched

- `docs/decisions/tui/launchpad-start-screen-redesign.md`
- `docs/reference/run-state.md`
- `internal/runview/review.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 800ms, lint 7.6s, markdown changed: docs/decisions/tui/launchpad-start-screen-redesign.md, docs/reference/run-state.md, test 25.6s, tidy 0s, docs 500ms; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
