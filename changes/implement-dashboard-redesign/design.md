# Design: Redesign implement live dashboard around stage, active components, review issues, and cost

## Context

The live `implement` dashboard lives in `internal/tui` (`dashboard.go`, `dashboard_events.go`, `dashboard_render.go`,
`keys.go`, `styles.go`) and renders over two inputs:

1. Live `orchestrate.Event` messages pushed during the run (`applyPosition`, `applyTask`, `applyCheck`, `applyUsage`,
   `applyLineup`, `applyFinish`).
2. The shared read-only `runview.View` reloaded on state saves (`internal/runview`).

```mermaid
flowchart LR
  ORCH[orchestrate events] --> MODEL[dashModel<br/>internal/tui]
  RV[runview.View<br/>internal/runview] --> MODEL
  VERDICT[verdict *.md files] -->|ParseVerdict| RV
  MODEL --> HOSTED["renderHosted<br/>(capped at 96 cols)"]
  MODEL --> SPLIT["render Overview/Focus<br/>(left master + right Live Inspector)"]
```

Today's bottlenecks in the code:

- `internal/runview/review.go` calls `orchestrate.ParseVerdict`, which already parses `Verdict.Issues []string`, but
  `runview.Review` only keeps `Issues int` and discards the issue text.
- `renderHosted` in `internal/tui/dashboard_render.go` clamps `width` to `wideContentMaxWidth` (96 columns), forcing
  single-column rendering even on wide terminals and causing mid-row truncation.
- `renderMasterPane` reserves the bottom half of the viewport for `renderActivityLimit` (Event Log) by default and hides
  `renderUsage` behind the `u` key (`m.usagePane`).
- `dashModel` tracks `m.stage` (`stageWorker`, `stageVerify`, `stageReview`, `stageApproved`, `stageHandoff`,
  `stageFailed`), `m.round`, and per-agent `started`/`finished`, but has no dedicated stage-start timestamp, no
  dedicated stage-bar renderer, and duplicates reviewer/round status across the worker row, reviewer row, and `Σ gate`
  row.
- `internal/tui/keys.go` is the source of truth for `DashboardKeys`, which `tools/docgen` renders into
  `docs/reference/commands.md`.

## Approach

### 1. Carry parsed review findings in `runview`

Extend `runview.Review` in `internal/runview/review.go` without breaking existing integer `Issues` callers or the
`internal/feed` wire format:

```go
type Review struct {
    // existing fields (File, Path, Reviewer, Verdict, Approved, Intent, Good, Issues int, Broken)
    Findings []string // parsed issue bullets from Verdict.Issues
}
```

Add a helper on `reviewIndex` to collect open findings across the latest review round's verdicts when multiple reviewers
ran (so reviewer 1's findings are not hidden when reviewer 2 wrote an approval later):

```go
type ReviewFinding struct {
    Reviewer string
    Text     string
}
```

Expose `OpenFindings []ReviewFinding` on `runview.View` (populated from the active phase's latest review round or the
final gate's latest review round whenever the newest verdict set is not cleanly approved; empty once approved). Existing
`feed` JSON fields remain intact.

### 2. Track live stage and verify timers in `dashModel`

In `internal/tui/dashboard.go` and `internal/tui/dashboard_events.go`:

- Add `stageStarted time.Time` (reset whenever `m.stage` transitions in `applyTask`, `applyHandoff`, or `applyLineup`)
  and `verifyStarted time.Time` / `verifyElapsed time.Duration` (set on `EventVerifyStarted`, frozen on
  `EventVerifyDone`).
- Add `logPane bool` replacing `usagePane bool` as the bottom/overlay toggle, bound to `l` (`l log` / `l status`).
- Record the latest warning/error banner (`alertBanner string`, populated on warning/error `EventLog` notes, holds, or
  conflict forecasts from `runView`) so hiding the Event Log never hides actionable alerts.
- Update `DashboardKeys` in `internal/tui/keys.go` so `l` toggles the Event Log (replacing `u` for usage).

### 3. New dashboard composition and responsive breakpoints

```mermaid
flowchart TD
  W{"Terminal width & mode"}
  W -->|Hosted, wide >= 120| H2["Header + Stage bar (full width)<br/>Left (~60%): Compact Plan · Components · Review Issues<br/>Right (~40%): Cost & Stats<br/>(press 'l' -> full-body Event Log)"]
  W -->|Hosted, medium 80..119| H1["Single column (full width, no 96-col cap):<br/>Header -> Stage bar -> Compact Plan -> Components -> Review Issues -> Cost & Stats"]
  W -->|Compact < 80 or height < 20| HC["Compact stack:<br/>Header -> Stage line -> Active Phase -> Components -> Top Issues -> 1-line Stats"]
  W -->|Headless non-hosted| HL["Overview: Left (Stage · Plan · Components · Issues · Stats) │ Right (Live Inspector)<br/>Focus ('v'): Minimap │ Full Live Inspector"]
```

Drop the `wideContentMaxWidth` (96-column) cap in `renderHosted`; cap only at a high ceiling (180 columns) so ultra-wide
monitors stay readable while normal and wide windows fill cleanly.

#### Section designs

1. **Stage bar (`renderStageBar`)** — 1 line directly under the header:
   - Left: context (`Phase 2/3 · Task 2/3` or `Phase 2/3 · Phase review` or `Final gate` or `Closing`) + compact loop
     pipeline (`Work ✓ → Verify ✓ → Review ✗ → Fix ● → Approve ○`) styled with the existing monochrome-plus-accent
     palette.
   - Right: round counter (`Round 2/3`) + live stage elapsed duration (`17s`).
   - On narrow viewports (`< 80` cols), collapse the pipeline to the active step badge (`P2/3 · Fix ● 17s · R2/3`).

2. **Compact Plan (`renderPlan`)** — short numbered rows, no multi-line prose wrapping:
   - Completed phases: one line (`✓ P1  Ship built-in standards…  $1.69  38m32s`); when 3+ consecutive phases are done,
     fold them into one summary line (`✓ P1–P3 (8 tasks)  $2.10  45m`).
   - Active phase: `▸ P2  Read root and nested REVIEW.md…  $0.57  21m51s`.
     - Tasks inside the active phase: fold completed tasks into one quiet line (`✓ 1–2 done · $0.57 · 21m51s`) and show
       only the active task (or next task) as a short numbered summary (first clause up to punctuation or width limit).
   - Queued phases: one compact line (`○ P3  Show review stack  1 task  c:low r:low`), folding 3+ queued phases.
   - Final gate row: `○ Final gate  Claude Sonnet 5.5` (or active state when running).

3. **Active Components (`renderComponents`)** — replaces `AGENTS` + duplicate `Σ gate` row:
   - Header divider: `COMPONENTS`.
   - Aligned rows for `worker`, each `reviewer`, and `verify`:
     - Agent rows show role, friendly model name, live state + elapsed duration (`● working 17s`,
       `✗ changes · 5 issues`, `✓ approved`, `○ idle`), and concise per-agent cost/tokens when width permits.
     - `verify` row shows `9/9 checks`, live or completed check pills (`lint ✓ 11s · test ● 42s`), and total elapsed
       duration (`● 42s` while running, `✓ pass 1m37s` when done). Failed check tails render directly beneath `verify`.
     - Drop the duplicate `Σ gate` row; round/loopback state belongs in the Stage bar and open findings belong in Review
       Issues.

4. **Review Issues (`renderReviewIssues`)** — conditional section shown only when findings are open:
   - Header divider: `REVIEW ISSUES (N)`.
   - Renders each item from `runView.OpenFindings` (falling back to any live review summary if the view has not reloaded
     yet) as a clean single-line entry, highlighting bracketed categories like `[Correctness]` or `[Docs]` and
     truncating cleanly to width.
   - Caps rows to the available height budget with a quiet `+K more` line if needed, and disappears automatically once
     the review approves.

5. **Cost & Stats (`renderStats`)** — visible by default (right column on wide hosted terminals; bottom band on medium
   and headless Overview):
   - Always shows run totals + token split & cache hit rate (`$2.27 · 32m36s`, `new 40k · cached 940k (96%) · out 12k`).
   - Shows three structured tables as vertical budget allows:
     1. **By Role** (worker, reviewer 1, …: active time, cost, share %).
     2. **By Stage / Time Ledger** (model, tools, verify, review: duration, %, compact bar).
     3. **By Model** (friendly model name, tokens, cost).
   - Per-phase cost and duration remain inline on the Compact Plan rows.
   - Under tight height budgets, drops By Model first, then By Stage, keeping totals + By Role visible.

6. **On-demand Event Log (`l` toggle)**:
   - Pressing `l` swaps the body (or left pane in headless mode) to the scrollable/tailed Event Log with a `l status`
     hint in the footer; pressing `l` again (or `esc`) returns to the primary status view.
   - Any active warning, conflict forecast, or hold/blocker renders as a single alert strip on the main screen so
     critical signals are never hidden behind `l`.

### Trade-offs and rejected options

- **Keep Event Log on the main screen as a 3-line tail (rejected):** Even 3 lines of timestamped `gv · ...` output
  compete with review issues and stats on normal terminal heights while adding no information the Stage bar and
  Components section do not already show. Putting the full log behind `l` gives both a cleaner default view and a fuller
  log when debugging.
- **Add separate tabs (`1 Status`, `2 Cost`, `3 Issues`, `4 Log`) (rejected):** Tabbing hides either costs or review
  issues at any given moment. Showing all four core signals simultaneously—and using two columns when wide—answers every
  question without keypresses.

## Verification

- Standard suite and checks: `go test -short ./...`, `golangci-lint run ./...`, `good-vibes docs lint`, and
  `good-vibes docs generate --check`.
- Model-frame rendering tests in `internal/tui` across key viewports:
  - Hosted wide (`140x40`): verifies two-column split (status left, stats right), no 96-col cap, stage bar with live
    timer, compact plan, active components without duplicate `gate` row, visible parsed review issues, and multi-level
    stats.
  - Hosted medium (`100x36`): verifies single-column full-width layout (uses all 100 cols), all sections stacked cleanly
    with no line exceeding viewport width.
  - Compact (`72x18`): verifies graceful degradation with stage line, active components, top review issues, and compact
    stats without panics or clipping.
  - Headless Overview (`120x36`) and Focus (`v`): verifies Live Inspector remains intact beside the updated left status
    column.
  - `l` toggle: verifies switching to Event Log and back (`l` / `esc`), and verifies warnings/holds still render on the
    primary view.
- `internal/runview` unit tests: verifies `Review.Findings` and `View.OpenFindings` populate from single-reviewer and
  multi-reviewer verdict files, and clear once the latest review approves.

## Risks

- **Tight vertical heights on short terminals:** With Stage bar, Plan, Components, Review Issues, and Stats all on the
  primary screen, a short single-column terminal could starve one section. Mitigated by explicit priority budgets
  (Stage > failing verify/active components > Review Issues > Compact Plan > Stats) and progressive table shedding in
  `renderStats`.
- **Existing TUI snapshot/string tests:** `internal/tui/tui_test.go` has extensive assertions on the old `AGENTS` /
  `gate` / `u usage` / 96-col hosted layout. Each phase updates the tests for the behavior it changes so the suite stays
  green at every phase boundary.
- **Generated docs drift:** Changing `DashboardKeys` in `internal/tui/keys.go` changes the generated section in
  `docs/reference/commands.md`; running `good-vibes fix` refreshes it.

## TODO

### Phase 1: Expose parsed review findings in runview

Complexity: low (extends existing verdict parsing in one package with clear patterns and no cross-package state)

Risk: low (additive read-model fields with direct unit test coverage and no wire-breaking changes to feed)

- [x] Extend `runview.Review` with `Findings []string` and `runview.View` with `OpenFindings []ReviewFinding` collected
      from the active phase or final gate's latest review round, clearing once approved, with unit tests in
      `internal/runview`.

### Phase 2: Stage bar, compact plan, active components, and review issues

Complexity: medium (coordinates live event timing, stage transitions, plan folding, component rows, and review-issue
rendering across `dashModel` and `dashboard_render.go`)

Risk: medium (replaces core dashboard sections verified primarily by model-frame string assertions)

- [x] Track `stageStarted`, `verifyStarted`/`verifyElapsed`, and `alertBanner` in `dashModel`, add `renderStageBar`
      (phase/task, pipeline step, round, elapsed timer), and compact `renderPlan` to numbered phase rows with folded
      completed tasks and short task summaries, with frame tests.
- [x] Replace the `AGENTS` and duplicate `gate` rows with `renderComponents` (aligned worker, reviewer, and verify rows
      with live durations and failed-check tails) and add `renderReviewIssues` displaying `runView.OpenFindings` when
      changes are requested, with frame tests.

### Phase 3: Always-visible cost & stats, responsive layout, and log toggle

Complexity: medium (introduces responsive wide two-column hosted layout, height-budget shedding for multi-level stats,
and `l` log toggle across hosted, compact, and headless modes)

Risk: medium (interactive keybinding and viewport layout behavior across multiple terminal widths, partially verified by
model-frame tests)

- [x] Promote multi-level Cost & Stats (`renderStats`: totals, token split, by role, by stage/time ledger, by model with
      progressive height shedding) onto the primary view, remove the 96-column cap in `renderHosted`, and add responsive
      wide (`>= 120` two-column), medium (`80..119` full-width single-column), and compact (`< 80`) layouts with
      multi-viewport tests.
- [x] Move the Event Log behind the `l` toggle (updating `DashboardKeys` in `internal/tui/keys.go` and footer hints),
      keep warnings/holds visible on the main view, and update the **Hosted dashboard** entry in `GLOSSARY.md` and
      `docs/guides/herdr.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
