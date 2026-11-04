# Design: Two-column master-detail layout for the implement start screen

## Context

The implement start screen and agent picker live in `internal/tui/form.go` (`roleForm`), managed by Bubble Tea programs
in `picker.go` (`pickerModel`, `Pick`, `PickForPhase`). The CLI opens this screen before starting work in
`internal/cli/implement.go` (`openPreview`).

Today, `roleForm.View(width int) string` renders a single vertical string using `strings.Builder`. It sequentially
invokes `renderResume`, `renderPlan`, `renderStyle`, `renderTeams`, `renderRoster`, `renderRow`, and `startHints`:

- The plan checklist is rendered at the top, disconnected from the phases roster below.
- Both the currently selected phase and the active agent role render the same selection cursor (`▸`), creating
  dual-focus ambiguity.
- Phase metadata is concatenated on a single line (`PhaseLabel + group + done/total + lineup`), causing ragged text due
  to varying phase name lengths.
- Agent rows concatenate harness, model, pricing, quality, and redundant trailing role notes (`"worker"`,
  `"reviewer 1"`) on one line.
- `startHints` renders a single flat string containing all global and role-specific shortcuts regardless of cursor
  position.

Constraints:

- `tui.Pick` must preserve its return type `*Selection` and behavior for callers in `internal/cli/implement.go`.
- Standalone picker mode (`PickForPhase`, where `brief` and `styles` are empty) must continue to function cleanly.
- The `roleEditor` modal overlays the entire view when editing an agent; its behavior remains intact.
- Terminals narrower than 80 columns cannot fit two bordered panels side by side and must degrade gracefully to a
  stacked layout.

## Approach

### Visual Structure and Layout

The start screen splits into three visual zones:

1. **Header Bar (`renderHeader`)**: A full-width container styled with `lipgloss.RoundedBorder()`. Displays:
   - Change slug: `Change: <slug>`
   - Interactive mode: `Mode: ◂ Orchestrated ▸` (switched via `←/→`)
   - Round limit: `Max Rounds: <n>` (for orchestrated styles)
   - Total progress: `Total Tasks: <done>/<total>`
   - Parallel teams: `Teams: <n>/<limit>` (when parallel groups exist) When continuing a stopped run, resume metadata
     (`run ID`, `phase/task/round`, and `stop reason`) is rendered in a compact banner directly below or within the
     header.

2. **Master-Detail Workspace (`renderTwoColumn`)**: When width is at least 80 columns,
   `lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)` renders two side-by-side bordered panels:
   - **Left Pane (Master, ~38% width)**: Border title: `1. Phases (<current>/<total>)`. Lists all phases in design
     order. Each phase renders as a 2-line block:
     - Line 1: selection marker (`▸`, `│`, or `  `) + phase index and truncated title.
     - Line 2 (muted): task badge (`0/2 tasks`) + compact tier summary pills (`[mid] + [top]`). A subtle horizontal
       divider (`───`) separates phases from the `Final Gate` row when enabled.
   - **Right Pane (Detail, ~60% width)**: Border title: `2. Phase <N> Assignment` (or `2. Final Gate Assignment`).
     Divided into two sections:
     - *Agent Config (top)*: `WORKER` (or `HARNESS`) followed by primary identity (`<harness> [<tier>] <model>`) and
       secondary telemetry sub-line (`<provider> · $<in>/$<out> · IQ <score> · <speed> t/s`). Followed by
       `REVIEWERS (<count>)` with the same format and a `+ Add reviewer` entry. Redundant trailing notes are removed.
     - *Phase Tasks Preview (bottom)*: Separated by a horizontal divider `───` and header
       `PHASE TASKS (<done>/<total>)`. Shows the task checklist for the currently selected phase, windowed around the
       next unfinished task with `planWindow`. On terminals narrower than 80 columns, the view falls back to a vertical
       single-column stack.

### Focus Management State Machine

Introduce an explicit pane focus enum in `roleForm`:

```go
type formFocus int

const (
	focusPhases formFocus = iota
	focusAgents
	focusHeader
)
```

Navigation rules:

- **Tab / Shift-Tab**: Cycles focus across active panes (`focusPhases -> focusAgents -> focusHeader`). If planning is
  disabled (single session or per-phase picker), `focusPhases` is skipped.
- **Active Border Accent**: The active pane is rendered with `focusStyle` (cyan rounded border); inactive panes use
  `idleStyle` (muted border).
- **Cursor vs Selection Indicator**:
  - In `focusPhases`: The highlighted phase shows the active pink cursor `▸` and bold text. Arrow keys `↑/↓` change the
    selected phase. Pressing `enter` transfers focus directly to `focusAgents`.
  - In `focusAgents`: The highlighted agent shows the active pink cursor `▸ `. The left pane's selected phase shows a
    static indicator bar (`│ `) and dimmed text, clearly showing which phase is being configured without competing
    cursors. Pressing `esc` returns focus to `focusPhases`.
  - In `focusHeader`: Arrow keys `←/→` switch run styles, and `+/-` adjusts teams.

### Contextual Keybind Footer

The bottom help bar (`startHints`) renders actions scoped to the active focus:

- In `focusHeader`: `←/→ change mode · tab next pane · s start · esc cancel` (plus `+/- teams` when applicable).
- In `focusPhases`: `↑/↓ select phase · enter configure phase · tab next pane · A apply to all · s start · esc cancel`.
- In `focusAgents`:
  `↑/↓ select agent · enter edit model · a add reviewer · d delete reviewer · tab next pane · esc back`.

Artificial Analysis attribution is displayed inside the `roleEditor` modal where models and quality scores are chosen,
freeing a line in the primary start screen.

### Rejected Options

- **Multi-step wizard modal**: Staging phase selection, agent picking, and task review into separate sequential screens
  increases friction. A master-detail view keeps all context visible while supporting one-key starts (`s`).
- **Collapsible phase accordions in a single column**: Expanding phases in-line creates large vertical jumps that push
  controls off screen. The side-by-side split keeps pane heights stable.

## Verification

- `go test ./...`, `golangci-lint run ./...`, and `good-vibes check` pass.
- **Unit test suite in `internal/tui/tui_test.go`**:
  - *Header consolidation*: validates rendering of change slug, mode selector, round limits, task count, and teams in
    the top box.
  - *Two-column layout*: validates horizontal split rendering, pane widths, and borders at width >= 80.
  - *Narrow fallback*: validates that terminal widths < 80 fall back to single-column rendering without line corruption.
  - *Focus state machine*: validates Tab cycling, active border styles, Enter from phases to agents, and Esc back.
  - *Cursor differentiation*: validates active `▸` cursor in focused pane and static `│` indicator on selected phase
    when agents pane is focused.
  - *Phase item formatting*: validates 2-line rendering, task badges, tier pills, and divider before final gate.
  - *Agent card formatting*: validates identity line, telemetry sub-line, removal of trailing notes, and task checklist
    filtering to the selected phase.
  - *Contextual footer*: validates dynamic shortcuts matching `focusHeader`, `focusPhases`, and `focusAgents`.
- **Manual verification**: run `good-vibes implement <slug>` on a multi-phase change, cycle panes with Tab, adjust
  models, and verify scannability and focus.

## Risks

- **Narrow viewport overflow**: On small terminals (< 80 columns), two bordered boxes cause severe line wrapping.
  *Mitigation*: Automatically fall back to single-column layout when terminal width is below 80 columns.
- **Vertical height clipping**: Phases with many tasks or configurations with many reviewers could overflow short
  terminals. *Mitigation*: Constrain task preview to 4-6 lines using `planWindow` and window phase lists with
  `windowRange`.
- **Single-session and standalone compatibility**: Single-session runs have no reviewers or multi-phase planning;
  `PickForPhase` has no brief. *Mitigation*: When `planning` is false, hide the phases pane and allow the agent pane to
  span the full layout.

## TODO

### Phase 1: Header consolidation and two-column layout shell

- [x] Consolidate run metadata, the interactive mode selector (`◂ Orchestrated ▸`), max rounds, total tasks, and teams
      into a single bordered top header box, removing duplicate mode lines. Add unit tests for header rendering and
      style switching.
- [x] Build the two-column master-detail container using `lipgloss.JoinHorizontal` (phases on left, agent config and
      task preview on right) with rounded borders, including a single-column fallback for widths under 80 columns.
      Update start screen view tests.

### Phase 2: Focus state machine and cursor differentiation

- [x] Add the `formFocus` state machine (`focusHeader`, `focusPhases`, `focusAgents`) with Tab and Shift-Tab navigation,
      accent border styling on the active pane (`focusStyle` vs `idleStyle`), and input routing.
- [x] Differentiate the active cursor (`▸`) in the focused pane from the inactive selection indicator (`│`) in the
      master list, wiring Enter in phases to focus agents and Esc in agents to return focus to phases. Add focus state
      transition tests.

### Phase 3: Master-detail component restyling

- [x] Restyle the phase list and final gate in the left master pane into two-line blocks with truncated titles, task
      count badges, and compact tier pills separated by a subtle divider. Update phase rendering tests.
- [x] Restyle agent cards in the right detail pane into primary identity lines and muted telemetry sub-lines, remove
      trailing redundant role notes, and relocate the phase tasks checklist under a dedicated divider. Update agent card
      and task preview tests.

### Phase 4: Contextual keybind footer and documentation

- [x] Implement the dynamic contextual footer bar showing shortcuts for the active focus pane, and relocate Artificial
      Analysis attribution to the role editor modal. Update footer shortcut tests.
- [x] Docs: update the start screen description in `docs/concepts/implement-sessions.md` to document the two-column
      layout, pane focus navigation with Tab, and contextual hotkeys, and run `good-vibes docs lint`.
