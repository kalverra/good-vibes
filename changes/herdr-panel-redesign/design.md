# Design: Redesign the Herdr panel for phase progress and parallel runs

## Context

The Herdr desktop app panel (`internal/herdr/mod/`) is a thin GPUI view over `good-vibes status --json`
(`internal/feed/feed.go`) and Herdr's live `terminals()`, `agents()`, and `spaces()` APIs. Two constraints govern this
layer:

1. **The binary owns all run and design logic.** The mod never parses `design.md` or `.good-vibes/runs/<id>/state.json`
   directly; every piece of state comes from `feed.Document`.
2. **Embedded mod installation tracks exact file hashes.** `internal/herdr/install.go` embeds `internal/herdr/mod/*` and
   writes `.gv-install.json`. Keeping the existing eight-file layout (`main.js`, `panel.js`, `feed.js`, `actions.js`,
   `spaces.js`, `document.js`, `mod.json`, `icon.svg`) avoids unnecessary churn in install records.

Today, `feed.Build` calls `watch.Load` (`internal/watch/watch.go`), which already loads `Snapshot.Lanes`, but
`feed.buildRun` discards `Snapshot.Lanes` and `run.Group.Lanes` metadata (`Verify`, `Pending`, `Worktree`, and
`Landed`). As a result, `panel.js` can only show a single `run.phase` at the top of the card, cannot tell which lane
worktrees have already landed and been removed, and fails to highlight blocked lane agents because `run.pending` holds a
base role (`reviewer-1`) or a lane role (`reviewer-1-p5`) that does not match `role.role` (`reviewer-1`) paired with
`role.team` (`p5`).

## Approach

### 1. Enrich `internal/feed` with per-lane state

Extend `feed.Run` in `internal/feed/feed.go` with `Lanes []Lane` (`json:"lanes"`), keeping `Version = 1` as an additive
change (empty slice `[]` when a run is not in a parallel group):

```go
type Lane struct {
	Number     int    `json:"number"`
	Team       string `json:"team"`
	Phase      int    `json:"phase"`
	PhaseName  string `json:"phase_name"`
	Task       int    `json:"task"`
	TasksDone  int    `json:"tasks_done"`
	TasksTotal int    `json:"tasks_total"`
	TaskText   string `json:"task_text"`
	Round      int    `json:"round"`
	MaxRounds  int    `json:"max_rounds"`
	Status     string `json:"status"`
	Verify     string `json:"verify"`
	Pending    string `json:"pending"`
	Worktree   string `json:"worktree"`
	Landed     bool   `json:"landed"`
}
```

- `buildLanes(run *orchestrate.Run, snapshot *watch.Snapshot, phases []Phase)` joins `run.Group.Lanes` with
  `snapshot.Lanes` and the per-phase task counts from `countTodo`:
  - `Team` is `fmt.Sprintf("p%d", saved.Phase)`.
  - `Landed` is `i < run.Group.Landed`.
  - `Worktree` is `saved.Worktree` when `!Landed`, and `""` once landed (since `landGroup` removes the lane worktree
    after saving the checkpoint).
  - `Verify` and `Pending` come from `saved.Verify` and `saved.Pending`.
  - `TasksDone` and `TasksTotal` come from the matching `Phase` entry in `phases`.
- In `pendingRole(run, snapshot)`, when `snapshot.Pending` is empty and a group lane has `lane.Pending != ""`, return
  `fmt.Sprintf("%s-p%d", lane.Pending, lane.Phase)` (unless `lane.Pending` already ends with `-p<n>`) so `Run.Pending`
  unambiguously identifies both the role and the lane.

### 2. Static status: segmented phase bar and collapsible phase plan

In `internal/herdr/mod/panel.js` and `internal/herdr/mod/actions.js`:

- **Change row (`Panel.row`)**:
  - Render one lifecycle pill (`waiting for accept`, `designed`, `implementing`, `done`, `rejected`) on the right and,
    when a run exists, a compact status dot + word (`running`, `stopped`, `done`) beside the slug.
  - Replace the single progress bar with `segmentedProgress(t, change.phases, done, total)`: when `change.phases` is
    non-empty, draw one horizontal segment per phase with `flex_grow` set to `Math.max(phase.tasks_total, 1)`, colored
    `t.done` when complete, `t.accent` when partially done or active, and `t.border` when untouched. Fall back to the
    single bar when `change.phases` is empty.
- **Selected change plan card (`Panel.planCard`)**:
  - Placechange-level actions in the plan header: **Design** and **Handoff** buttons (`changeDocumentButtons(t, change)`
    in `actions.js`) and, for a `designed` change with no run, the primary **Run** button.
  - Render a collapsible phase checklist from `change.phases`:
    - Consecutive completed phases (`tasks_done >= tasks_total && tasks_total > 0`) fold into a single clickable summary
      row (`✓ Phases 1–3 · 29/29 tasks`), toggled via `this.expandedDonePhases`.
    - Active phases (any phase with `0 < tasks_done < tasks_total`, the current `run.phase`, or any running/stopped lane
      in `run.lanes`, or the first open phase when idle) render one row each with phase number, title, and `done/total`.
    - Consecutive untouched tail phases after the active set fold into a single clickable summary row
      (`○ Phases 10–11 · 0/24 tasks`), toggled via `this.expandedQueuedPhases`.

### 3. Run progress: top alert banner, HUD strip, and phase lane cards

In `internal/herdr/mod/panel.js`, `internal/herdr/mod/actions.js`, and `internal/herdr/mod/spaces.js`:

- **Stopped / blocked alert banner (`Panel.stopBanner`)**:
  - When `run.status === "stopped" || run.status === "failed"` or any live agent terminal reports `blocked`, render a
    top banner inside the run card before any telemetry or lane rows.
  - `cleanStopReason(reason)` strips nested role prefixes (`^(\s*(?:worker|reviewer[- ]\d+(?:-p\d+)?)\s*:\s*)+/i` and
    `^prompt\s+\S+\s+in\s+\S+:\s*/i`) and trailing `; transcript: \S+` paths so the banner shows the core message.
  - Find the blocked role and terminal via `isRoleBlocked(run, lane, role, terminal)` (matching
    `lane.pending === role.role`, `run.pending === role.role`, `run.pending === `${role.role}-${role.team}``, or the
    agent name appearing in `run.stop_reason`).
  - Place `[Peek <Role>]` (when a live terminal matches) and `[Resume]` (`resumeButton(change, run)` from `actions.js`)
    directly inside the banner.
- **Compact telemetry and pipeline HUD (`Panel.runHud`)**:
  - Row 1: `elapsed · $cost · branch` on the left, and the main `worktreeButton(run)` on the right.
  - Row 2: status pills for `round r/max` (when `run.lanes.length === 0`), `verify <status>`, and
    `review <verdict> · B blockers · N nits`. When `run.review?.file` is set, clicking the review pill splits the
    markdown viewer on that file (replacing the separate bottom `Review` button).
- **Short model names and deduplicated lineup (`shortModel`, `lineupSummary`)**:
  - Strip provider path prefixes (`^.*\/models\//` and `^[^/]+\//` when a slash path is present) so
    `fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017` displays as `deepseek-v4p1-flash-1017`.
  - Show the default worker and reviewer model lineup once in the team/lanes header; individual agent pills omit the
    model string unless a lane overrides the first lane's lineup.
- **Phase lane cards (`Panel.laneRows`) vs sequential team (`Panel.sequentialTeam`)**:
  - When `run.lanes.length > 0`:
    - Partition lanes into active/blocked/done vs queued (a lane is queued when it has no live terminal,
      `tasks_done === 0`, `round <= 1`, and is not blocked).
    - Order visible lanes with blocked lanes first, then active lanes with live terminals or in-progress tasks, then
      completed lanes.
    - Each lane card renders:
      1. Header row: status dot, `Phase N: Name`, `tasks_done/tasks_total`, `r<round>/<max_rounds>`, and inline
         `laneWorktreeButton(run, lane)` when `!lane.landed && lane.worktree`.
      2. Task line (for blocked or active lanes with `task_text`): truncated task description.
      3. Compact horizontal row of clickable agent pills (`Worker`, `Reviewer 1`) showing live status dot, status word
         (`needs you` when blocked), and inline `pin` button.
    - Queued lanes collapse into a single clickable footer (`+ N queued phases (Phases 10–11) — not started`) that can
      expand on click.
  - When `run.lanes.length === 0`:
    - Render the current phase and task text above a compact list of clickable agent rows with shortened model names.

## Verification

- Standard suite: `golangci-lint run ./... --fix && go test ./... && go run ./cmd/good-vibes docs lint`
- Feed golden and unit tests in `internal/feed/feed_test.go`:
  - Verify `running-change` (which has a parallel group in `testdata/project`) emits `lanes` with per-lane phase names,
    task counts, worktree paths, landed flags, and pending roles.
  - Verify a landed lane clears `worktree` and sets `landed: true`.
- Mod validation in `internal/herdr/install_test.go`:
  - `go test ./internal/herdr/...` passes, including `TestInstallMakesStateCurrent` and `TestCheckEmbeddedMod` (when
    `herdr-app` is on `PATH`).

## Risks

- **Golden file updates in `internal/feed/testdata/document.golden.json`:** Adding `lanes` to `feed.Run` changes the
  expected JSON output for all runs in `document.golden.json`. Update the golden file in the same task as the `feed.go`
  change.
- **Narrow side-panel widths in Herdr:** Horizontal agent pills and header rows can clip if too many items sit on one
  line. Use `flex_wrap()` on pill rows and `truncate()` with `min_w(0)` on phase and task titles so narrow panels wrap
  cleanly.

## TODO

### Phase 1: Per-lane status in the feed

- [x] Add `Lane` and `Run.Lanes` to `internal/feed/feed.go`, populate per-lane progress, verify, pending, landed, and
  worktree fields from `orchestrate.Run` and `watch.Snapshot`, qualify parallel `Run.Pending` with `-p<phase>`, and
  update `internal/feed/feed_test.go` and `internal/feed/testdata/document.golden.json`.

### Phase 2: Redesign the Herdr panel UI

- [ ] Update `internal/herdr/mod/panel.js`, `internal/herdr/mod/actions.js`, and `internal/herdr/mod/spaces.js` to
      render the segmented phase progress bar on change rows, the collapsible phase checklist with header document
      buttons on the selected change, the top stopped/blocked alert banner with inline Peek and Resume actions, the
      compact HUD and clickable review pill, and the parallel phase lane cards with shortened model names, inline lane
      worktree buttons, and collapsed queued phases.
- [ ] Docs: update `docs/guides/herdr.md` and `docs/reference/commands.md` to describe the `lanes` feed array and the
  redesigned panel layout, then run `good-vibes docs lint`.
