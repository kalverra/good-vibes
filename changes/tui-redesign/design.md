# Design: Redesign TUI visual system and start screen flow

## Context

All four terminal UI surfaces live in `internal/tui` and read from one shared stylesheet (`internal/tui/styles.go`):

- **Start screen and boundary picker:** `internal/tui/picker.go` wraps `roleForm` and `roleEditor` in
  `internal/tui/form.go`. `roleForm` edits an `orchestrate.Draft` (which owns `StartPlan`, `ResumePlan`, per-phase
  `Roster`, `FinalLineup`, `Pair`, and `Teams`). `tui` never computes plan defaults or cadence suggestions; it only
  renders and mutates `orchestrate.Draft`.
- **Live dashboard:** `internal/tui/dashboard.go` and `internal/tui/dashboard_render.go` render a read-only
  `runview.View` in three layouts: Overview (master-detail split), Focus (minimap + full-width inspector), and
  `renderHosted` (status-only single column for the hosted dashboard in Herdr). Key documentation in
  `docs/reference/commands.md` is generated from `internal/tui/keys.go` by `tools/docgen`.
- **Landing screen:** `internal/tui/land.go` renders `landModel` (`readyView`, `signingView`, `landedView`) over the
  `ship` package's landing state.
- **End-of-run report:** `internal/tui/report.go` prints `RenderRunReport` and `RenderNextSteps` to stdout via lipgloss.

All orchestration contracts (`orchestrate.Draft`, `runview.View`, `ship`) stay unchanged. Every edit in this change
stays inside `internal/tui` (plus any derived `docs/reference/commands.md` update if `keys.go` wording changes).

## Approach

### 1. Shared visual system (`internal/tui/styles.go`)

Replace the current 4-neon palette (`#F780E2` pink, `#00D7FF` cyan, `#3AD900` green, `#FFD75F` yellow) with a calm
semantic palette and small layout helpers shared by every surface:

```mermaid
flowchart TD
  PAL[Shared Palette<br/>default fg · soft gray · muted gray<br/>1 accent · muted ok/warn/fail] --> FRAME[Framing Helpers<br/>capped reading width ~88 cols<br/>headerRule · sectionRule · footerHints]
  FRAME --> FORM[form.go<br/>Launchpad · Phase Customizer · Model Picker]
  FRAME --> DASH[dashboard_render.go<br/>Overview · Focus · Hosted]
  FRAME --> LAND[land.go<br/>Ready · Signing · Landed]
  FRAME --> REP[report.go<br/>Run Report · Next Steps]
```

- **Color roles:**
  - `colorText` (default/light fg): titles, chosen models, active rows.
  - `colorSoft` / `colorMuted` (two grays): field labels, `default` cells, dividers, secondary metadata, key hints.
  - `colorAccent` (calm blue/cyan, e.g. `#5FAFFF` / `#5FD7FF`): active cursor (`▸`), primary action pill
    (`[ enter  Start ]`), and custom override markers (`*`).
  - Semantic status/risk only: `okStyle` (muted green for pass/done), `warnStyle` (muted amber for `med` risk / hold /
    warnings), `failStyle` (muted red for `high` risk / failures). Low risk renders in `subtleStyle` so it stays quiet.
- **Framing helpers:**
  - `contentWidth(termWidth, maxWidth int) int`: caps single-column layouts at `88` columns (falling back to full width
    on narrow terminals) so half-screen and full-screen terminals look equally balanced.
  - `renderHeaderBar(title, meta string, width int) string`: bold title on the left, muted stats on the right, followed
    by one thin `─` rule.
  - `renderFooterHints(pairs []KeyHelp, width int) string`: plain `key action` pairs separated by two spaces, replacing
    heavy boxed key pills.

### 2. Start screen progressive disclosure (`internal/tui/form.go`)

Replace the always-split two-pane `focusPhases` / `focusAgents` layout with a three-mode state machine driven by
`roleForm`:

```mermaid
stateDiagram-v2
  [*] --> Launchpad: start / resume preview
  [*] --> PhaseEditor: boundary PickForPhase (single phase or gate)
  Launchpad --> ModelPicker: w (worker) or r (reviewer)
  Launchpad --> PhaseCustomizer: p (customize phases)
  PhaseCustomizer --> ModelPicker: w (worker) or r (reviewer) on selected row
  ModelPicker --> Launchpad: enter / esc (when opened from Launchpad)
  ModelPicker --> PhaseCustomizer: enter / esc (when opened from PhaseCustomizer)
  PhaseCustomizer --> Launchpad: esc (done)
  Launchpad --> [*]: enter / s (start) or esc (cancel)
  PhaseCustomizer --> [*]: s (start)
```

- **Launchpad (default view):** Single-column layout capped at 88 columns.
  - Header: `Implement  <slug>` (or `Resume  <slug>`) with phase count, task progress, and change ratings.
  - Controls shown once:
    - `Preset`: `◀ Pair: <name> ▶` (cycles `StartPlan.Choices` via `←/→`, including single session, pairs, config, and
      profiles, with muted usage note like `used 37/50 runs`).
    - `Worker`: run-wide worker model (`all N phases`, or `<model> + K overrides` when phases differ) with `[w]`.
    - `Reviewer`: run-wide reviewer (`final gate only` or review plan summary, plus override count) with `[r]`.
    - `Cadence`: `◀ final gate only ▶` / `risk-based` / `every phase` / `custom` cycled with `c` (updates
      `orchestrate.Draft` phase cadences without opening the phase table).
    - `Teams`: shown only when the design has parallel groups (`t` cycles team count).
  - `Next up`: current phase title and first unchecked task (2 lines max).
  - Footer: prominent `[ enter  Start ]` plus `w worker  r reviewer  p phases  m rounds (N)  esc`.
  - When `StartChoice` is single session (non-planning), the Launchpad hides `Reviewer`, `Cadence`, and `p phases`,
    showing only `Preset`, `Worker`, and `Next up`.
- **Phase Customizer (opened via `p`):** Single-pane aligned table capped at 96 columns.
  - Columns: `#`, `PHASE`, `RISK`, `BUILD`, `REVIEW`.
  - One line per phase plus a divider and the `Final gate` row (when enabled).
  - Cells matching the run default render as muted `default`; per-phase overrides render in accent with `*`.
  - Compact 2-line context footer below the table shows the selected phase's task count, ratings, risk rationale, and
    next task—replacing the old permanent right-hand pane.
  - Keys: `↑/↓` select row, `r` set reviewer, `w` set worker, `c` cycle cadence for that phase, `x` reset row to
    default, `s` start, `esc` return to Launchpad.
- **Model Picker (`roleEditor`):** Keeps harness + model selection and custom model input, restyled into aligned columns
  (`MODEL`, `PROVIDER`, `COST (in/out)`, `IQ`, `SPEED`) with a clean header naming the target
  (`Select Reviewer (Phase 2: ...)`). Pricing, provider, IQ, and speed live only here, never on the Launchpad or Phase
  Customizer.
- **Boundary picker (`PickForPhase`):** When `brief == nil` and `start == nil`, opens directly in a compact single-phase
  or final-gate view using the same Launchpad row grammar (`Worker`, `Reviewers`, `enter confirm`, `esc keep`).

### 3. Live dashboard (`internal/tui/dashboard_render.go`, `internal/tui/dashboard.go`)

- **Header:** Uses `renderHeaderBar` (`Implement  <slug> · <profile>` left, `<done>/<total> tasks · <cost> · <elapsed>`
  right, single `─` divider).
- **Compact agent roster strip:** Replace the 6-line rounded box cards (`renderCard`, `renderMoreCard`,
  `renderVerifyCard`, `renderGateCard`) with a 1-line-per-row aligned table under `AGENTS`:
  `▸ 1  worker    DeepSeek V4.1  working` / `2  reviewer  Claude Sonnet  idle` / `─  verify    3/3 checks     pass`.
  When verify fails, show the compact failure tail directly beneath the verify row (preserving `verifyGateBlock`
  visibility).
- **Calm Live Inspector:** Keep the single vertical `│` divider between left master pane and right Live Inspector.
  Replace neon cyan/yellow/green `read`/`edit`/`bash` badges with uniform muted-label alignment (`read`, `edit`, `run`)
  so errors (`failStyle`) and passes (`okStyle`) stand out.
- **Plain footer:** Replace boxed `keyPillStyle` chips with `renderFooterHints`, keeping every existing keybinding from
  `DashboardKeys` intact.
- **Hosted dashboard (`renderHosted`):** Applies the same header, 1-line agent strip, and plain footer in a single
  column capped at 96 columns.

### 4. Landing screen and end-of-run report (`internal/tui/land.go`, `internal/tui/report.go`)

- **Landing screen (`land.go`):** Apply `renderHeaderBar` (`Land  <slug>` / `Sign  <slug>` / `Landed  <slug>` + right
  run ID), aligned key-value metadata rows (`Branch`, `Target`, `Status`), and right-aligned `[ key ]` action rows so
  keys are not duplicated between inline `(o)` and the footer. Preserve every keybinding in `LandingKeys` and
  `LandingRecoveryKeys`.
- **End-of-run report (`report.go`):** Apply the calm palette (bold default fg slug instead of pink, muted stats and
  dividers) and align the `Models` table columns (`model`, `tokens`, `cost`, `time`) and `Next` command list.

### Trade-offs and rejected options

- **Keep two-pane start screen with calmer colors (rejected):** Still wastes space on ultrawide terminals, truncates
  phase text on half-screen terminals, and forces per-phase complexity onto the 90% single-worker/single-reviewer case.
- **Keep boxed agent cards in the dashboard (rejected):** Cards consume 6+ vertical lines per row, squeezing the Plan
  and Activity log on half-screen terminals; a 1-line strip fits 4–5 agents in the same space and aligns statuses
  vertically.

## Verification

- Run `go test ./internal/tui/...` and `golangci-lint run ./internal/tui/...` (plus full `go test -short ./...`).
- Verify start-screen state transitions and rendering at both narrow (`80x24`), half-screen (`100x36`), and wide
  (`180x45`) widths:
  - Launchpad default render shows preset, worker, reviewer, cadence, and next task without repeating model names across
    phases.
  - Cycling presets (`←/→`), editing run-wide worker (`w`) and reviewer (`r`), cycling cadence (`c`), opening Phase
    Customizer (`p`), overriding a single phase's reviewer (`r`), resetting (`x`), returning (`esc`), and confirming
    (`enter`/`s`) all produce the exact `Selection` (`Roles`, `Roster`, `Final`, `Pair`, `Teams`, `Plan`) expected by
    `orchestrate.Draft`.
  - Single-session choice, resume preview (`ResumePlan`), and boundary picker (`PickForPhase`) render cleanly and return
    valid selections.
- Verify dashboard Overview, Focus, Compact, and Hosted layouts render the 1-line agent roster, preserve verification
  failure tails, and honor all `DashboardKeys`.
- Verify landing screen (`ready`, `signing`, `landed`, recovery states) and `RenderRunReport` / `RenderNextSteps` output
  under both color and `NO_COLOR` rendering.

## Risks

- **Hidden start-screen workflows:** `form.go` supports single session, pairs, profiles, resume previews, parallel team
  counts, and boundary pickers. Missing a mode transition could hide a control like team count or final-gate editing.
  Mitigation: cover every mode explicitly in `internal/tui/tui_test.go` against `orchestrate.Draft` outputs.
- **Terminal width edge cases:** Capped widths and aligned columns can wrap or clip below 80 columns. Mitigation: test
  every redesigned view at 80, 100, and 180 columns and ensure `ansi.StringWidth` stays within bounds.
- **Existing string-matching tests:** `internal/tui/tui_test.go` (~288 KB) asserts on rendered labels and key hints;
  updating views requires updating obsolete layout assertions without weakening behavioral assertions on `Selection` and
  `dashModel` state.

## TODO

### Phase 1: Unify shared TUI palette and framing helpers

Complexity: low (Local edits to `internal/tui/styles.go` and new layout helpers with clear patterns and no state
transitions.)

Risk: low (Compiler and existing `internal/tui` tests catch broken style references immediately, and changes are trivial
to revert.)

- [x] Replace the neon palette in `internal/tui/styles.go` with the calm monochrome-plus-accent palette (default fg, two
      grays, one accent color, muted semantic `ok`/`warn`/`fail` styles, and quiet `read`/`edit`/`run` stream labels),
      and add shared framing helpers (`contentWidth`, `renderHeaderBar`, `renderFooterHints`, and risk/status badge
      helpers) with unit tests covering narrow and wide widths.

### Phase 2: Redesign the start screen into Launchpad, Phase Customizer, and Model Picker

Complexity: medium (Replaces `formFocus` two-pane navigation in `internal/tui/form.go` with a three-mode state machine
over `orchestrate.Draft` while preserving pairs, profiles, single session, resume preview, boundary pickers, team count,
and final gate contracts.)

Risk: medium (Interactive keybindings and layout behavior across multiple start modes rely on string and state tests in
`internal/tui/tui_test.go` that cannot fully verify visual ergonomics.)

- [x] Refactor `roleForm` in `internal/tui/form.go` to default to the single-column Launchpad view (header bar, preset
      switcher, run-wide worker/reviewer/cadence rows, optional team count, next-task preview, and single-key actions)
      while keeping single-session, resume-preview, and `PickForPhase` boundary flows working, with updated tests in
      `internal/tui/tui_test.go`.
- [x] Add the on-demand Phase Customizer table (`p`) in `internal/tui/form.go` (one aligned line per phase plus the
      final gate row, muted `default` cells, highlighted custom overrides, per-row worker/reviewer/cadence/reset keys,
      and a 2-line selected-phase context footer) and restyle `roleEditor` into an aligned tabular Model Picker showing
      provider, cost, IQ, and speed, with tests in `internal/tui/tui_test.go`.

### Phase 3: Compact the live dashboard roster and calm stream styling

Parallel: surfaces

Complexity: medium (Replaces multi-line boxed agent/verify/gate cards with a 1-line aligned roster strip across
Overview, Compact, and Hosted layouts in `internal/tui/dashboard_render.go` while preserving row-budget math and
verification failure tails.)

Risk: medium (Dashboard layout budgets and scroll/pin interactions span multiple viewport sizes and hosted vs headless
modes, where regressions disrupt live run visibility.)

- [x] Update `internal/tui/dashboard_render.go` and `internal/tui/dashboard.go` to use the shared header bar, replace
      boxed agent/verify/gate cards with a compact 1-line-per-row `AGENTS` strip (preserving verification failure tails
      and pin indicators), tone down Live Inspector tool badges, and switch the footer to plain muted key hints across
      Overview, Focus, Compact, and Hosted modes, updating dashboard tests in `internal/tui/tui_test.go`.

### Phase 4: Align landing screen and end-of-run report to the shared visual system

Parallel: surfaces

Complexity: low (Single-column layout polish in `internal/tui/land.go` and `internal/tui/report.go` using Phase 1's
shared helpers, with no state machine or orchestration changes.)

Risk: low (Landing actions and report formatting have focused unit test suites in `internal/tui/land_test.go` and
`internal/tui/report_test.go`, and all existing keybindings stay unchanged.)

- [x] Restyle `readyView`, `signingView`, and `landedView` in `internal/tui/land.go` with the shared header bar, aligned
      metadata rows, and right-aligned `[ key ]` action rows without duplicating inline shortcut hints, updating
      `internal/tui/land_test.go`.
- [x] Restyle `RenderRunReport` and `RenderNextSteps` in `internal/tui/report.go` to use the calm palette, subtle header
      divider, and aligned `Models` and `Next` columns, updating `internal/tui/report_test.go`.

## Reviews

- [x] Phase 2 review: claude@claude-sonnet-5-5
- [x] Phase 3 review: claude@claude-sonnet-5-5
- [x] Final review: claude@claude-sonnet-5-5
