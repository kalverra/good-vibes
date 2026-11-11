# Phase 3 handoff: Show the review plan

## Done

- `orchestrate.ReviewPlan` and `PlanReview` compute where a run reviews from the default cadence, the roster, and the
  final lineup. They reuse `ReviewLabel`'s rule: a change-cadence phase is reviewed only when the final gate has a
  reviewer. `None` reports a run with no review anywhere. Table tests cover the default, phase, task, mixed, and
  no-review rosters, an explicit cadence beating the default, an empty final reviewer list, an empty roster, and
  `None`.
- The header's `Review:` line now comes from `PlanReview`: `Review: once, at the final gate · [top]`,
  `Review: after every phase · [top]`, `Review: after every task · [top]`,
  `Review: phases 2–3 per phase · final gate reviews all`, and `Review: none · verify only` in the warning tone. The
  render tests check each form at 120 and at 80 columns.
- Phase rows are three lines: the title with its `effort med` tag (`effort med (from change)` muted when inherited,
  warning tone for a phase's own hard rating), the task count, and labeled pills such as
  `build [mid] · final review` or `build [mid] · review [top] per phase`. An unreviewed phase reads
  `build [mid] · no review` in the warning tone. The final row reads `fix [mid] · review [top]` and adds
  `reviewers from run` only when `ReviewersFrom` is `run`; an empty gate warns with `no review`.
- `lineupTiers` is gone. `rolePills`, `lineupPills`, and `labeledReview` draw labeled pills, so no pill is anonymous.
  The final row swaps the worker label to `fix`, and a change row names the final review instead of printing reviewers
  that do not run there.
- `phaseWindow` sizes the phase list from the form height, caps it at six rows, and reserves the header, footer, pane
  border, divider, final row, and scroll notes. It also reserves the resume header's extra lines.
- A change-cadence phase hides its saved reviewers in the detail pane, `itemCount`, `addIndex`, the `a` and `d` keys,
  and the cursor path. The pane says `The final gate reviews this phase ([top]). Press c to review it on its own.`,
  and the reviewers stay in the lineup, so the first `c` brings them back. A boundary picker, which has no phase pane,
  allows `c` from its agents pane. Tests cover the cadence round trip, the saved reviewers, and the boundary path.
- Tests also cover the 120-column layout, the selected phase and final row inside 80x24, the effort tag tones, and the
  phase window shrinking for a resume header.
- Docs: `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, and `docs/reference/commands.md` describe the
  `Review:` line, three-line rows, labeled pills, hidden change-cadence reviewers, the boundary picker's `c`, and the
  effort tags. `GLOSSARY.md` gains `Review cadence` and `Review plan`.

## Deviations

- `lineupPills` takes the worker label and the review text explicitly (`lineupPills(lineup, workerLabel, review,
  style)`) instead of the design's `lineupPills(lineup, labels)`. The final row needs `fix` instead of `build`, and a
  change row needs the final-review label with no reviewer pills. `rolePills` and `labeledReview` keep the shared
  formatting in one place.
- The design named `effortBadge` for the phase tag. `effortBadge` still draws the header's compact badge; a new
  `effortTag`/`effortTagText` renders the row's `effort med (from change)` text so the row can measure it and pick the
  muted or warning tone.
- `phaseWindow` subtracts the resume header's lines (one, or two with a stop reason). Found while checking the
  design's 80x24 resume case: without the reservation, a resume at some heights spends the extra header line on the
  pane and pushes the final gate off-screen. `TestPhaseWindowReservesResumeHeaderLines` covers it.

## Open issues

- The old labels survive only in `changes/` and `docs/decisions/`, where they are history. Source, fixtures, and docs
  carry the new wording.
- `phaseWindow` reserves a fixed number of header and footer lines. A very narrow terminal can wrap the header's
  metadata past that estimate. The change only promises 120 columns and 80x24, and both are covered.
- Hiding a change-cadence phase's reviewers is deliberate, but it means a person who set them no longer sees them until
  they press `c`. The detail line names the key and the gate.

## Next-phase notes

- This is the last phase. The close-out owns the ADR and the final docs sweep.
- Keep the labels sourced from `CadenceLabel` and `ReviewLabel`. The start screen adds only the `build`, `fix`, and
  `review` pill words and `(from change)`; it has no second string table.
- `rg "review at end|review none"` should return only `changes/` and `docs/decisions/` before closing.
- `go test ./...`, `golangci-lint run`, and `good-vibes docs lint` pass before `good-vibes done`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/orchestrate/roster.go`
- `internal/orchestrate/roster_test.go`
- `internal/orchestrate/run_test.go`
- `internal/tui/form.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, task-8, task-9
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 1
