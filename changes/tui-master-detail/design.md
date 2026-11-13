# Design: Master-detail implement TUI layout

## Context

The live dashboard lives in `internal/tui/` (`dashboard.go`, `dashboard_events.go`, `dashboard_render.go`, `inline.go`,
`styles.go`) and observes `orchestrate.Event` values alongside periodic `runview.View` reloads
(`internal/runview/runview.go`). Non-dashboard TUI screens (`form.go`, `picker.go`, `land.go`, `model_display.go`) share
`styles.go` and `inline.go` helpers (`hint`, `fit`, `wrapInline`, `okStyle`, `selectedStyle`).

Today's rendering pipeline has four structural bottlenecks:

1. **Three-tier vertical stack (`dashboard_render.go`):** `render()` stacks `renderHeader`, `renderPlan` (hard-capped at
   `min(width, 100)`), `renderLanes`, `renderAgents`, and `renderDrawer` (capped at
   `min(max(m.height-18-planLines, 3), 10)`). Overview Mode leaves the top-right empty on wide terminals and starves the
   Live Inspector vertically, forcing operators to jump into `viewFocus` via `1`–`9` or `v`.
2. **Expanded completed tasks and flat Final Gate (`renderTaskLine`, `renderFinalGate`):** Completed and queued tasks
   call `wrapInline(task.Text, ...)` across multiple lines, pushing active work down. `renderFinalGate` draws one
   `subtleStyle` line even while `stage` is `verify` or `fix`, and `runview.FinalGate` omits `Round`/`MaxRounds` even
   though `orchestrate.GateState` tracks `Round`. Task/phase cost and duration strings vary in width, causing horizontal
   drift, while `formatCost` (`$.3f`) disagrees with `formatPlanCost` (`$.2f`).
3. **Agent cards vs. verification visibility (`renderAgents`, `cardBody`):** Worker cards leave lines 3–4 blank, and
   verification checks (`m.checks`, `m.runView.Final.Checks`) appear only inside the single-line pipeline under the
   active task.
4. **Noisy `m.logs` and split `agentInspector` (`dashboard_events.go`, `dashboard.go`):** `apply()` pushes every
   `EventLog`—including raw `NoteText` markdown fragments (`...`, `*`, `-`) and `NoteAction` lines—into `m.logs` (Global
   Activity). Meanwhile `agentInspector` stores `tools []inspectorToolEntry` separately from `thoughts strings.Builder`,
   so `inspectorStream` prints all tool calls before all thoughts instead of chronological order.

```mermaid
flowchart LR
  Orch["orchestrate.Event + runview.View"] --> Apply["dashModel.apply()"]
  Apply -->|EventLog: NoteText / NoteAction| Logs["m.logs (Global Activity spam)"]
  Apply -->|EventLog: split tools & thoughts| Insp["agentInspector (non-chronological)"]
  Apply -->|EventCheck| Checks["m.checks / m.laneChecks"]
  Logs --> Drawer["Bottom Drawer (<=10 rows)"]
  Insp --> Drawer
  Checks --> Pipe["1-line task pipeline chip"]
```

Three invariants constrain the design:

- `runview.View` remains the read-only source of truth for phase state, task completion, saved task/phase spend, and
  persisted check rows so the dashboard always agrees with `status` and `watch`.
- `styles.go` symbols used by `form.go`, `picker.go`, and `land.go` keep their existing meanings; new dashboard visual
  treatments add dedicated styles or dashboard-local helpers.
- Viewports below `compactViewportWidth` (`80` cols) or `compactViewportHeight` (`20` rows) degrade to single-column
  rendering (`renderCompact`, `renderCompactFocus`).

## Approach

### 1. Event Log filtering and chronological Live Inspector

Separate lifecycle events from raw agent streams at `dashModel.apply()` (`dashboard_events.go`) and unify
`agentInspector` (`dashboard.go`, `dashboard_render.go`).

```mermaid
flowchart LR
  EV["orchestrate.Event"] --> Route{"Event kind"}
  Route -->|Lifecycle: run, roles, phase, task, verify, review, gate, stop, done| Log["Event Log (m.logs)"]
  Route -->|EventLog from gv or NoteError| Log
  Route -->|EventLog from agent: NoteAction / NoteText / NoteError| Coalesce["Fragment cleanup + agentInspector.entries"]
  Route -->|EventCheck / Final.Checks| GateView["Verify Gate state (card + inspector banner)"]
  Coalesce --> Right["Right Pane: Live Inspector"]
  GateView --> Right
```

**Event Log (`m.logs`):** Stop calling `m.pushNote` on `EventLog` when `!event.AgentRole.IsZero()` and
`event.Note != harness.NoteError`. Keep `m.logs` strictly for:

- Lifecycle transitions emitted by `applyLineup`, `applyTask`, `applyVerify`, `applyReview`, `applyReviewSkip`,
  `applyHandoff`, `applyFinish`, and Final Gate stage changes.
- Runner diagnostics (`event.AgentRole.IsZero()`, i.e. `"gv"`) and agent errors (`harness.NoteError`).
- Keep `activityDivider("Event Log", ...)` (toggled with `Usage` on `u`) with clean role tags (`gv`, `verify`, `worker`,
  `reviewer-1`) and semantic status glyphs (`✓`, `✗`, `↺`, `▸`).

**Chronological `agentInspector`:** Replace `tools []inspectorToolEntry` and `thoughts strings.Builder` with a single
ring buffer `entries []inspectorEntry` (`inspectorEntryLimit = 300`) and `verdicts []taskVerdict`:

```go
type inspectorKind int

const (
    entryTool inspectorKind = iota
    entryThought
    entryError
)

type inspectorEntry struct {
    at     time.Time
    kind   inspectorKind
    verb   string
    arg    string
    text   string
    failed bool
}
```

Add `cleanThoughtFragment(text string) string` before appending `NoteText`: strip leading/trailing whitespace, drop
punctuation-only or markdown-bullet-only tokens (`...`, `*`, `-`, `•`, `—`, single-character noise like `v`), and
coalesce consecutive `entryThought` appends into the trailing entry (up to a paragraph wrap cap, e.g. 240 runes) unless
the previous fragment ended sentence/line punctuation or a non-thought entry intervened. `inspectorStream` renders
`entries` in chronological arrival order using `toolBadge` for actions and `italicStyle` for thoughts.

**Verification Gate output in the Live Inspector:** Add `activeChecks() []orchestrate.CheckState` on `dashModel`
(reading `m.runView.Final.Checks` when in Final Gate, the focused/running lane's checks in parallel groups, or
`m.checks` sequentially). Whenever `m.stage == stageVerify` or any active check has state `CheckRunning` or
`CheckFailed`, render a compact **Verification Gate** header block at the top of the Live Inspector showing each check's
status, elapsed/duration, log filename, and the `Tail` lines of any failed check.

### 2. Progressive plan disclosure, tabular columns, and active Final Gate

Remove the `min(width, 100)` cap in `renderPlan` and `renderLanes` so the plan fills its pane width (`leftWidth` in
Master-Detail, `width` in Compact).

- **Task rows (`renderTaskLine`):** Completed (`task.Done`) and queued (`!current && !done`) tasks render on
  **one line** using single-line inline truncation (`fitInline`), keeping backticked code spans styled without wrapping
  across multiple rows. Only the active task (`current && !done`) wraps via `wrapInline` and renders the live
  pipeline/check badges underneath.
- **Fixed-width right-aligned metadata columns:** Align phase lines, task lines, and the Final Gate onto shared trailing
  columns (`cost` in a fixed 7-char right-aligned cell, `│`, `duration` in a fixed 7-char right-aligned cell, plus
  status/progress). Standardize cost formatting via `formatPlanCost` (`$%.2f` for `>= 0.01`, `$%.4f` below) across
  header, plan, usage table, and agent cards, eliminating `$0.79` vs `$0.790` drift.
- **Active Final Gate (`renderFinalGate`, `runview.FinalGate`):** Add `Round int` and `MaxRounds int` to
  `runview.FinalGate` (populated from `run.Gate.Round` and effective max rounds in `finalGateOf`). When `gate.Stage` is
  active (`verify`, `fix`, `review`), expand Final Gate just like an active task: show
  `▸ Final Gate (<Stage> Round X/Y)`, active worker/reviewer summary, aligned cost/time (from `m.taskElapsed()` /
  `m.inFlight()` when live), and live check badges (`[✓ build] [✓ lint] [⠋ test]`). When idle (`Stage == ""`), render
  one muted line; when `Stage == "approved"`, render `✓ Final Gate`.

### 3. Two-column Master-Detail layout and Verify Gate card

Replace Overview Mode's 3-tier vertical stack in `render()` with a 2-column Master-Detail split between the full-width
`renderHeader` and `renderFooter`:

```text
+-------------------------------------------------------+------------------------------------------------+
| good-vibes implement · <slug>  [effort] · <profile>   | Tasks: X/Y  │  Cost: $Z.ZZ  │  ⏱ 37m55s        |
+-------------------------------------------------------+------------------------------------------------+
| ── Execution Plan ─────────────────────────────────── | ── Live Inspector: [1] worker ★ (following) ── |
| ✓ Phase 1: ...              2/2 tasks   $0.28 │ 7m30s |  [Verify Gate banner if running/failed]        |
| ▾ Phase 2: ...              3/3 tasks   $0.51 │ 22m35s|                                                |
|   ✓ 1. Collapsed done task...           $0.24 │ 11m38s|  15:04:01 EDIT  internal/tui/dashboard.go      |
|   ▸ 2. Active task full wrapped text    $0.12 │  4m58s|  › Updating master-detail pane widths...       |
|      └─ [◉ worker] ──▸ [✓ lint · ⠋ test]              |                                                |
|                                                       |                                                |
| ── Roster & Gates ─────────────────────────────────── |                                                |
| ╭─ [1] worker · ... ★ ─╮  ╭─ [2] reviewer 1 · ... ──╮ |                                                |
| ╰──────────────────────╯  ╰─────────────────────────╯ |                                                |
| ╭─ [V] Verify Gate ────╮  ╭─ [Σ] Gate Consensus ────╮ |                                                |
| ╰──────────────────────╯  ╰─────────────────────────╯ |                                                |
|                                                       |                                                |
| ── Event Log (u usage) ────────────────────────────── |                                                |
| 09:25:14  verify  ✓ dprint (0.4s)                     |                                                |
+-------------------------------------------------------+------------------------------------------------+
| [ctrl+c] quit · [a] attach · [1-9] pin · [v] focus · [u] usage · [j/k] scroll                          |
+--------------------------------------------------------------------------------------------------------+
```

**Split geometry and height budgeting:**

- `masterDetailWidths()` splits `width - 3` into ~55% left (`leftWidth = max(width*11/20, 42)` clamped so
  `rightWidth >= 34`) and ~45% right (`rightWidth = width - 3 - leftWidth`).
- `bodyHeight = max(m.height - lineCount(header) - lineCount(footer), 6)` (defaulting to `24` when `m.height <= 0`).
- Inside the left column (`renderMasterPane(leftWidth, bodyHeight)`), allocate vertical budgets deterministically:
  1. Reserve at least `3` rows for the Event Log (or Usage pane) and `1`–`2` rows per card row for Roster & Gates.
  2. Cap the plan/lanes block to the remaining budget so Roster & Gates and Event Log never clip off the bottom on a
     20–24 row terminal.
- Right column (`renderDetailPane(rightWidth, bodyHeight)`) gets the full `bodyHeight`, matching Focus Mode's viewport
  tracking in `inspectorViewport(index)` so `j`/`k`/`↑`/`↓` scroll smoothly in Overview Mode too.

**Roster Grid & Verify Gate Card:**

- Add `renderVerifyCard(width int)` with `cardBodyHeight = 4`:
  - Line 1: state (`✓ passed`, `⠋ running`, `✗ failed`, `○ waiting`) + failure budget (`fails N/M`) when
    `m.verifyFails > 0`.
  - Lines 2–4: up to 3 check rows from `activeChecks()` (`✓ lint 0.4s`, `⠋ test 3.1s`, `↺ vet reused`, collapsing extra
    checks into `+N more`).
- Upgrade Worker card (`cardBody` for `agent.index == 0`) to use all 4 lines: status+sparkline, unified usage, current
  step/action (`Step: <doing>` or `<detail>`), and task/fix-round context.
- Arrange Worker, Reviewers, `[V] Verify Gate`, and `[Σ] Gate Consensus` in a responsive grid (`cardsPerRow` based on
  `leftWidth`: 1 col below `48`, 2 cols for `48..95`, up to 4 cols above `95`).

**Mode & keybinding refinement:**

- Pressing `1`–`9` in Overview Mode pins that agent in the right-hand Live Inspector (`m.autoFollow = false`,
  `m.focusedAgent = index`) **without** forcing `viewFocus`.
- Pressing `v` toggles `viewFocus` (30% vertical Pipeline Minimap + compact agent list, 70% full-verdict Live Inspector)
  for deep verdict history or extra-wide log reading.
- Pressing `f` resumes auto-follow (`★ following`) and resets scroll in both modes; `esc` returns to Overview Mode and
  resumes auto-follow; `j`/`k`/arrows scroll in both modes.
- Below `compactViewportWidth` (`80`) or `compactViewportHeight` (`20`), `renderCompact` and `renderCompactFocus` remain
  single-column.

### 4. Semantic color hierarchy and footer keybinding badges

Add dashboard semantic styles in `styles.go` while leaving shared `form.go`/`land.go` styles intact:

- **Completed items:** `doneTextStyle` (`Foreground(colorMuted)`) for completed phase titles, task text, and totals,
  paired with `okStyle` (`colorGreen`) only on the `✓` glyph.
- **Active items:** `activeTextStyle` (`Bold(true).Foreground(colorText)`) for the active phase/task/Final Gate text,
  `labelStyle` (cyan) for `▸` markers and active focus (`★`), `warnStyle` (amber) for waiting/rework/running verify, and
  `failStyle` (red) for failures/changes requested.
- **Footer pills:** `dashHint(key, action)` renders `key` with `keyPillStyle`
  (`Bold(true).Foreground(colorText).Background(colorCodeBg).Padding(0, 1)`) + `hintStyle` action description, and
  right-aligns or visually separates the roster note (`agents follow the saved phase roster`) when room allows.

### Alternatives considered

- **Keep the 3-tier vertical stack and only collapse completed tasks.** Rejected: wide terminals still leave the
  upper-right empty, and the Live Inspector stays cramped beneath the cards.
- **Drop Focus Mode (`v`) completely.** Rejected: Focus Mode still provides a dedicated full-verdict breakdown
  (`intent`, `good`, `bad`) and 70%-width stream when an operator wants maximum inspector room on a small window.
- **Persist per-task historical gate check arrays in run checkpoints.** Rejected: adds state-file churn for completed
  tasks where `✓` already implies verification passed; showing live check rows on active work and Final Gate avoids
  schema bloat.

## Verification

Standard checks: `go test ./...`, `go fmt` on changed Go files, `good-vibes docs lint`, and
`good-vibes check tui-master-detail`.

Focused unit and render tests in `internal/tui/tui_test.go` and `internal/runview/runview_test.go`:

1. **Event Log vs. Inspector stream:** Verify `NoteText` fragments (`...`, `*`, `-`, `v`) and `NoteAction` lines do not
   enter `m.logs`; verify `EventLog` errors, `"gv"` notes, and lifecycle events (`phase started`, `verify`, `review`,
   `approved`) do enter `m.logs`; verify `agentInspector` preserves exact chronological interleaving of tools, errors,
   and coalesced thoughts.
2. **Verify Gate output in Inspector:** Verify running and failed `CheckState` rows render inside the Live Inspector's
   Verification Gate block with elapsed times and failure `Tail`.
3. **Progressive disclosure & alignment:** Verify completed and queued tasks render on 1 line, only the active task
   wraps, active Final Gate expands with `Round X/Y` and check badges, cost precision matches between header, plan, and
   cards (`$0.79`), and right-aligned cost/duration columns align vertically.
4. **Master-Detail layout & Verify card:** Verify wide frames (e.g. `140x40`, `100x30`, `80x24`) place Plan + Roster
   Grid (including `[V] Verify Gate` and 4-line Worker card) + Event Log on the left and full-height Live Inspector on
   the right; verify `1`–`9` pins without switching to `viewFocus`, `v` toggles `viewFocus`, `j`/`k` scroll in Overview
   Mode, `u` swaps Event Log/Usage, and `<80x20` falls back to compact single-column.
5. **Color & footer pills:** Verify completed phase/task text uses `doneTextStyle` rather than full-line `okStyle`,
   active rows use active styling, and footer keys render with `keyPillStyle` without regressing `form` or `land` tests.

## Risks

- **Vertical overflow in left column on 20–24 row terminals:** Stacking Plan + Roster Grid + Event Log in 20 rows can
  squeeze the plan or log to zero. Mitigate by computing explicit row budgets in `renderMasterPane` (guaranteeing
  minimum rows for Event Log and Roster Grid, and windowing the plan before dropping rows).
- **Card grid wrapping at `80–95` cols:** A 2-column card grid inside a ~44-col left pane yields ~21-col cards. Mitigate
  with a `leftWidth < 48` 1-column card fallback and concise 4-line formatting verified at `80x24`.
- **Over-aggressive fragment coalescing:** Dropping short `NoteText` lines could hide legitimate single-word output.
  Mitigate by dropping only pure-punctuation/bullet tokens and preserving alphanumeric short tokens via coalescing.
- **Test coupling to old Overview/Focus transitions:** Existing `tui_test.go` assertions expect `1`–`9` to set
  `viewFocus` and `Global Activity` as the divider title. Update those tests deliberately alongside the behavior change
  in the same phase.

## TODO

Effort: medium (coordinates Bubble Tea layout geometry, responsive grid math, event routing, stream coalescing, and
runview/doc updates across multiple `internal/tui` files and tests.)

### Phase 1: Clean Event Log and chronological Live Inspector

- [x] Filter `m.logs` to lifecycle transitions, runner notes, and errors; replace `agentInspector`'s split buffers with
      a chronological `entries` ring buffer that cleans and coalesces fragmented `NoteText` tokens; add unit tests in
      `internal/tui` covering noise filtering, chronological interleaving, and fragment cleanup.
- [x] Add `activeChecks()` and render a Verification Gate block in the Live Inspector showing running checks and failed
      check `Tail` output, with unit tests for sequential, lane, and final-gate checks.

### Phase 2: Progressive plan disclosure, tabular columns, and active Final Gate

- [x] Collapse completed and queued tasks to one truncated inline-styled line, remove the 100-column plan cap, align
      phase/task/gate cost and duration columns to fixed widths, and unify cost precision (`formatPlanCost`) across
      header, plan, and cards, with render tests.
- [x] Populate `Round` and `MaxRounds` on `runview.FinalGate` and expand active Final Gate stages in `renderFinalGate`
      with worker/reviewer context and live check badges; add `internal/runview` and `internal/tui` tests.

### Phase 3: Two-column Master-Detail layout and Verify Gate roster card

- [x] Add `[V] Verify Gate` card, upgrade Worker card lines 3–4 (`doing` step and task/round context), and arrange
      Roster & Gates in a responsive multi-column grid sized to its container width, with render tests across narrow and
      wide widths.
- [x] Switch `render()` Overview Mode to the 2-column Master-Detail split (Plan + Roster Grid + Event Log/Usage on left,
      full-height Live Inspector on right) with explicit row budgeting, update `1`–`9` to pin in place while `v` toggles
      Focus Mode and `j`/`k`/`f`/`u`/`esc` work in Overview Mode, keep `<80×20` compact degradation, and update/add
      `internal/tui` layout and interaction tests.

### Phase 4: Semantic color hierarchy, footer badges, and docs

- [ ] Apply muted styling to completed phase/task text with green `✓` glyphs, semantic active/warning/fail accents, and
      `keyPillStyle` footer badges in `styles.go` and `dashboard_render.go` without altering `form.go` or `land.go`,
      with render tests.
- [ ] Docs: update `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` for the Master-Detail layout,
      Verify Gate card, Event Log vs. Live Inspector split, and keybinding behavior, and run `good-vibes docs lint`.
