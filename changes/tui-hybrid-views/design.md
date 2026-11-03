# Design: Hybrid DAG and Live Inspector TUI Views

## Context

Package `internal/tui` provides the Bubble Tea live terminal interface for `good-vibes implement` runs. The view is driven by `dashModel`, which processes `orchestrate.Event` values delivered through Bubble Tea messages. Today, `dashModel.render()` draws four sections vertically:
1. `renderHeader`: single-line HUD with run stats.
2. `renderPlan`: expandable phase and task list.
3. `renderAgents`: single horizontal row of agent cards (up to 4, with a `+N more` overflow card).
4. `renderActivity`: tail of runner and harness log notes framed by a divider.

Activity lines are trimmed to 200 characters in `internal/harness` line narrators, and card bodies truncate agent prose to a single line (`▸ I reviewed the Phase 1...`). When multiple reviewers run concurrently, users cannot see agent thoughts, task-level verdicts, or gate consensus without leaving the dashboard via session attach (`a`).

## Approach

### 1. View State Machine

Introduce two layout modes managed by a `viewMode` enum:
- `viewOverview` (default): Top section displays the collapsible phase/task plan, middle section displays a 3-stage DAG pipeline with a Gate Consensus card, and bottom section is a 50/50 horizontal split drawer with Global Activity on the left and Live Inspector on the right.
- `viewFocus`: Top bar collapses the active phase to a 1-line summary. The left pane (30% width) renders a vertical Pipeline Minimap. The right pane (70% width) renders the full-height Live Inspector with verdict breakdown, scrollable tool calls, and streaming thought prose with inline code spans.

State fields added to `dashModel`:
```go
type viewMode int

const (
    viewOverview viewMode = iota
    viewFocus
)

type agentInspector struct {
    tools        []inspectorToolEntry
    thoughts     strings.Builder
    lastThought  time.Time
    verdicts     []taskVerdict
    scrollOffset int
}
```

### 2. Focus and Auto-Follow Controller

- `focusedAgent int`: Index of the currently inspected agent (0 for worker, 1..N for reviewers).
- `autoFollow bool`: Defaults to `true`. When active, automatically points the Live Inspector to whichever agent is currently `orchestrate.AgentWorking`. If multiple reviewers work at the same time, follow the agent with the most recent event and mark its card with a `★` badge.
- Pressing `1`-`9` sets `focusedAgent` to that agent, sets `autoFollow = false`, and marks the Inspector header with `[PINNED]`. In `viewOverview`, pressing `1`-`9` also transitions to `viewFocus`.
- Pressing `f` re-enables `autoFollow = true` and clears `[PINNED]`.
- Pressing `v` toggles between `viewOverview` and `viewFocus`.
- Pressing `esc` in `viewFocus` switches back to `viewOverview` and re-enables `autoFollow`.
- Pressing `j`/`k` or Up/Down scrolls the Live Inspector stream.

### 3. Polish and DAG Card Density

- **Remove text truncation from cards:** Stop rendering single-line clipped prose inside DAG cards. Use that line for inline task verdict pills (such as `[✔][✔][⠋] 0 Block · 1 Nit`).
- **Throughput sparklines:** Add a 5-bar Unicode sparkline (`▁▂▄▆█`) to each active card driven by a rolling window of output tokens per second.
- **Gate Consensus node:** Add a terminal DAG card summarizing reviewer convergence (`⏳ 1/2 Reviewing`, approved count, blocker count, nit count).
- **Rework loop indicator:** When a reviewer reports blockers and initiates a worker retry, flip connector arrows (`◀──`) and badge the worker card with `(Round 2: Fixing)`.

### 4. Split and Responsive Layouts

Use Lipgloss horizontal joins for the bottom split in Overview Mode and the sidebar split in Focus Mode. Calculate pane widths dynamically from terminal width `m.width`. If width drops below 80 columns or height drops below 20 lines, fall back to a compact single-column layout to prevent visual clipping.

## Verification

Run all unit tests and linter checks with `go test ./...` and `golangci-lint run`. Verify behavior with tests in `internal/tui/tui_test.go`:
- Test Overview Mode rendering: verify presence of worker card, reviewer cards, gate consensus card, global activity split, and live inspector pane.
- Test Focus Mode rendering: verify 1-line collapsed header, 30% pipeline minimap, and 70% live inspector pane.
- Test mode transitions: verify `v`, `1`-`9`, `esc`, and `f` switch modes and update auto-follow/pinning flags.
- Test sparkline generation: verify correct Unicode levels across constant, rising, and zero token speeds.
- Test rework loop display: verify connector arrow reversal and round indicator when blockers occur.
- Test small terminal degradation: verify graceful fallback when width < 80 or height < 20.

## Risks

- **Memory growth from long streams:** Agent inspector buffers could grow during long runs. Bound inspector log history to a fixed maximum (200 entries per agent) using a FIFO eviction policy.
- **Terminal overflow on narrow screens:** Multi-column layouts can wrap or break borders on small terminals. Enforce minimum width checks and clamp pane widths with `ansi.Truncate`.

## TODO

### Phase 1: State structures, inspector buffering, and sparklines

- [x] Add `viewMode`, focus state, and `agentInspector` buffers to `dashModel` in `internal/tui/dashboard.go`
- [x] Implement throughput sparkline calculations and Unicode bar rendering in `internal/tui/sparkline.go`
- [x] Record tool calls, task verdicts, and thought text into agent inspector buffers in `internal/tui/dashboard_events.go`
- [x] Add unit tests for inspector buffering, auto-follow resolution, and sparkline rendering in `internal/tui/tui_test.go`
- [x] Docs: none (internal data structures and buffering)

### Phase 2: Overview Mode layout and polished DAG cards

- [x] Implement the Gate Consensus card and rework loop connectors in `internal/tui/dashboard_render.go`
- [x] Add sparklines and verdict pills to agent cards in `internal/tui/dashboard_render.go`
- [x] Implement the 50/50 split bottom drawer with Global Activity and Live Inspector in `internal/tui/dashboard_render.go`
- [x] Add unit tests for Overview Mode layout and Gate Consensus rendering in `internal/tui/tui_test.go`
- [x] Docs: none (Overview Mode rendering changes)

### Phase 3: Focus Mode layout and keyboard navigation

- [x] Implement Focus Mode 1-line phase summary and vertical Pipeline Minimap in `internal/tui/dashboard_render.go`
- [x] Implement full-height Live Inspector with verdict breakdown, tool history, and streaming thoughts in `internal/tui/dashboard_render.go`
- [x] Implement keyboard handling for `v`, `1`-`9`, `f`, `esc`, and scrolling keys in `internal/tui/dashboard.go`
- [x] Add unit tests for Focus Mode rendering, mode toggles, and inspector scrolling in `internal/tui/tui_test.go`
- [x] Docs: update live dashboard description in `docs/concepts/orchestrated-runs.md`

### Phase 4: Viewport responsiveness and documentation

- [ ] Add narrow viewport degradation (<80 columns, <20 lines) to `internal/tui/dashboard_render.go`
- [ ] Add unit tests for narrow viewport layout fallbacks in `internal/tui/tui_test.go`
- [ ] Update dashboard keybindings table in `docs/reference/commands.md`
- [ ] Docs: index updated docs and verify with `good-vibes docs lint`
