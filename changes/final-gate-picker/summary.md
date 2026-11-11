---
slug: final-gate-picker
run: 20261111-151739-final-gate-picker
outcome: done
generated: 2026-11-11T16:50:34Z
---

# Run summary: final-gate-picker

## Outcome

- Status: done
- Branch: final-gate-picker
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 9 of 9
- Phases: 3
- Checkpoints: 10
- Duration: 1h21m
- Cost: $1.11
- Input tokens: 53775988
- Output tokens: 327062
- Cache read tokens: 52435468

## Phases

### Phase 1: Ask for the final gate lineup

Tasks:

- [x] Add `RoleRequest.Final` and `FinalVerify`, and `runner.selectFinalRoles` between `beginFinalGate` and `finalGate`. An answer replaces the final worker and reviewers and sets `ReviewersFrom`; nil, unchanged, no picker, no `Final`, and an approved gate write nothing. Test confirm, edit, dismiss, resume mid-stage, crash after `beginFinalGate`, and no-reviewer answers with a fake picker.
- [x] Add `formOptions.gate` and `PickOptions.gate`. The form gets the `Final Gate Assignment` title, the `Final reviewers` section, the whole-change line, no cadence key, and the no-reviewer warning. Wire `Dashboard.openPick`, `tui.PickForPhase`, and the `implement.go` closure to set it from `request.Final`. Test the form in gate mode and the dashboard path.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` (Picking agents, Final gate), `docs/reference/config.md`, `docs/reference/commands.md`, and `docs/guides/herdr.md` so the final gate is one more boundary the picker covers.

Phase totals: 3 checkpoints, 29m26s, $0.34, 16612093 input / 97008 output / 16205178 cache tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

- `orchestrate.RoleRequest` carries `Final` and `FinalVerify`. A final request names no phase; `Current` is the saved
  gate lineup. `FinalVerify` says whether final verify commands exist, so a picker can warn when it leaves the gate
  nothing to run.
- `runner.complete` now runs `beginFinalGate`, then `selectFinalRoles`, then `finalGate`. `selectFinalRoles` asks through
  the existing `RolePicker` only when the picker is set, the gate exists, the gate is not approved, and `run.Final` is
  set. A nil or unchanged answer writes nothing. A changed answer replaces the final worker and reviewers, keeps the
  run's `MaxRounds`, validates the lineup, and sets `ReviewersFrom` to `final` only when the reviewer list changed. The
  ask happens after the gate is saved, so a crash or a dismissed form resumes into the gate and asks again.
- `formOptions` carries `gate` and `finalVerify`. In gate mode the form is the single-lineup picker with the
  `Final Gate Assignment` title, the `Reviews the whole change after the last phase.` line, `Final reviewers (n)`, no
  cadence key, and the warning `none · the gate has nothing to run` when no reviewer and no verify command remains.
- `PickOptions` carries `Gate` and `FinalVerify`; `tui.PickForPhase`, `Dashboard.openPick`, and the `implement.go`
  closure set them from `request.Final` and `request.FinalVerify`, and the phase label stays empty for a final request.
- Tests cover a replaced lineup (saved before the ask, new worker and reviewer used, `ReviewersFrom` changed, round
  budget kept), an unchanged answer, dismissal, a nil picker, no `Final`, an approved gate, a resume mid-fix-stage with
  unchanged and changed workers, a crash after `beginFinalGate`, and clearing every reviewer with no verify commands.
  Gate form and dashboard tests cover the title, the whole-change line, the reviewer heading, the cadence key doing
  nothing, the warning tone, submit, and `esc`.
- Docs: `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, `docs/reference/config.md`, and
  `docs/guides/herdr.md` describe the final gate as one more picker boundary, its resume and dismissal behavior, and
  the form's fields.

### Phase 2: Name review the same everywhere

Tasks:

- [x] Change `CadenceLabel` and `ReviewLabel` to `final review` and `no review`. Update the feed golden JSON, the expectations in the CLI, TUI, feed, and watch tests, and the comments in `feed.go` and `panel.js`. Check that `rg` finds no old label outside `docs/decisions/`.
- [x] Docs: replace the old labels in `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, and `docs/guides/herdr.md`.

Phase totals: 2 checkpoints, 5m15s, $0.07, 1552341 input / 16077 output / 1425050 cache tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

- `orchestrate.CadenceLabel` returns `final review` for change cadence and keeps `review per phase` and
  `review per task`. `orchestrate.ReviewLabel` returns `no review` for a change-cadence phase with no reviewer and no
  final gate fallback. No surface has its own string table; the feed, `--print`, `status`, the watch view, the herdr
  chip, and the start screen all print these labels.
- `internal/feed/testdata/document.golden.json` now carries `final review` and `no review`. The expectations in
  `internal/cli/implement_test.go`, `internal/tui/tui_test.go`, `internal/feed/feed_test.go`, and
  `internal/watch/render_test.go` match.
- Comments in `internal/feed/feed.go` and `internal/herdr/mod/panel.js` quote the new labels.
- Docs: `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, and `docs/guides/herdr.md` use the new
  labels wherever they quote the old ones.
- `rg "review at end|review none"` over the repo finds no source, fixture, or doc outside `changes/` and
  `docs/decisions/`.

### Phase 3: Show the review plan

Tasks:

- [x] Add `orchestrate.PlanReview` and `ReviewPlan`, and draw the header's `Review:` line from it. Cover default, phase, task, mixed, and no-review rosters with table tests, and the header render in each.
- [x] Redraw the phase rows as three lines (`build [mid] · final review`, `review [top] per phase`, `no review`), the final row as `fix [..] · review [..]` with `reviewers from run`, and the effort tag as `effort med` with `(from change)` when inherited. Replace `lineupTiers` with labeled pills, size the phase window from the form height, and test at 120 columns and 80x24.
- [x] Hide a change-cadence phase's reviewers in the detail pane and in `itemCount`, `addIndex`, and the `a`/`d` keys. Show the one-line pointer to the final gate, and allow `c` from the agents pane in a boundary picker. Test the cadence round trip and the saved reviewers.
- [x] Docs: update the start screen paragraphs in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`, the start screen paragraph in `docs/reference/commands.md`, and `GLOSSARY.md` if the labels need an entry.

Phase totals: 5 checkpoints, 47m13s, $0.71, 35611554 input / 213977 output / 34805240 cache tokens

Checkpoints: task-6, task-7, task-8, task-9, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 2; verify failures: 2
- Final verify: passed
- Open issues: none
