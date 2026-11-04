# Design: Consolidate the Herdr panel and add run, phase, and agent telemetry

## Context

The Herdr panel (`internal/herdr/mod/`) renders the JSON payload produced by `good-vibes status --json`
(`internal/feed`). Three seams connect orchestrator execution to the panel UI:

1. **Orchestrator usage accounting (`internal/orchestrate`):**
   - `Checkpoint` (`internal/orchestrate/state.go`) stores `DurationMS`, `CostUSD`, `HasCost`, `InputTokens`,
     `OutputTokens`, and `CacheReadTokens` per completed task or handoff, but drops which role (`worker`, `reviewer-1`,
     `reviewer-2`, `integrator`, `final-reviewer-1`) spent those tokens, dollars, and milliseconds.
   - `lane.callHarness` (`internal/orchestrate/lane.go`) only attaches `logWriter` (which parses `harness.LineNarrator`
     usage deltas and calls `lane.addTaskUsage`) when `l.r.opts.Observer != nil`. When `good-vibes implement` runs in
     plain mode (`--ui plain`, which is the default inside Herdr terminals), `Observer` is `nil`, so `callHarness` skips
     `logWriter` and never captures stream token or cost deltas.
   - `lane.taskTotals` (`internal/orchestrate/task_totals.go`) lives only in memory on `lane` until a task is approved
     and appended to `Checkpoints`. While a task or review loop is in flight—or when a run stops mid-task on a
     blocker—`state.json` has no record of the turns already completed in that task.
   - In parallel phase groups (`internal/orchestrate/group.go`), each lane runs in its own worktree with a mirrored
     `state.json`. When a lane completes and lands in design order (`landLane`), `laneTotals` collapses all of
     `saved.Checkpoints` into a single `phase` checkpoint on the parent `Run`.

2. **Watch and status feed projection (`internal/watch`, `internal/feed`):**
   - `watch.Load` (`internal/watch/watch.go`) reads `state.json`, any parallel lane `state.json` files, and the newest
     `review-*.md` file in the run directory. It exposes only one run-wide `Snapshot.Review`, so parallel runs cannot
     show per-lane review verdicts.
   - `feed.Build` (`internal/feed/feed.go`) computes `Run.CostUSD` by summing `run.Checkpoints` and unlanded
     `lane.Checkpoints`, and computes `Run.ElapsedSeconds` as wall-clock `Updated - Started`. It drops token counts and
     active duration from `Run`, omits usage from `Phase`, `Lane`, and `Role`, and copies `Cursor.Roles` onto every
     `Phase` in `planPhases` without per-role telemetry.

3. **Herdr panel rendering (`internal/herdr/mod/panel.js`, `spaces.js`, `actions.js`):**
   - `list()` in `panel.js` always renders a top list of `row()` cards, followed by `detail(selected)` which renders
     both `planCard()` and `runCard()`. When a project has a single change, the same change header and progress appear
     three times.
   - `phasePlan()` only folds completed phases when they are not in `activePhaseNumbers(change)` and only folds
     untouched phases when `index > lastActive`. In parallel runs where an earlier phase is still active (`Phase 14` at
     `2/3`) while `Phase 15` is `3/3`, contiguous folding breaks and active phases render both in `planCard()` and in
     `laneRows()`.
   - `laneRows()` sorts lanes by `laneRank` (`blocked`, `active`, `completed`) instead of phase number, keeps completed
     unlanded lanes (`tasks_done >= tasks_total`) expanded as active cards, and lets `matchTerminal()` match idle or
     stale terminals for completed phases.
   - `phaseRow()` renders `phase.number` in a left badge and `phase.name` (`"Phase 1: Git read path"`) beside it without
     stripping the leading `Phase 1:` prefix.
   - `agentPill()` nests a bordered `pin`/`pinned` button inside every 22px role pill (`pinButton()`).
   - `internal/herdr/install_test.go` asserts that `internal/herdr/mod/` embeds exactly 8 files
     (`assert.Len(t, record.Files, 8)`), so changes should stay within the existing 8 module files.

## Approach

### 1. Per-role and in-flight usage tracking in `internal/orchestrate`

Extend `internal/orchestrate/state.go` with a reusable `UsageTotals` value type and attach role breakdowns to both
`Checkpoint` and `Cursor`:

```go
type UsageTotals struct {
	DurationMS      int64                `json:"duration_ms,omitempty"`
	CostUSD         float64              `json:"cost_usd,omitempty"`
	HasCost         bool                 `json:"has_cost,omitempty"`
	InputTokens     int                  `json:"input_tokens,omitempty"`
	OutputTokens    int                  `json:"output_tokens,omitempty"`
	CacheReadTokens int                  `json:"cache_read_tokens,omitempty"`
	Roles           map[string]RoleUsage `json:"roles,omitempty"`
}

type RoleUsage struct {
	DurationMS      int64   `json:"duration_ms,omitempty"`
	CostUSD         float64 `json:"cost_usd,omitempty"`
	HasCost         bool    `json:"has_cost,omitempty"`
	InputTokens     int     `json:"input_tokens,omitempty"`
	OutputTokens    int     `json:"output_tokens,omitempty"`
	CacheReadTokens int     `json:"cache_read_tokens,omitempty"`
}
```

- **`Checkpoint.Roles`:** Add `Roles map[string]RoleUsage` (`json:"roles,omitempty"`) to `Checkpoint`. Existing fields
  on `Checkpoint` (`DurationMS`, `CostUSD`, `HasCost`, `InputTokens`, `OutputTokens`, `CacheReadTokens`) remain intact
  so existing `state.json` files and `summary.md` readers continue to work unchanged.
- **`Cursor.InFlight`:** Add `InFlight *UsageTotals` (`json:"in_flight,omitempty"`) to `Cursor`. While a task or handoff
  is executing on a sequential cursor or a parallel lane cursor, `lane` updates `cursor().InFlight` after each turn and
  persists it on `save()`. When `approve` (task), `checkpointPhaseFix`, or `checkpointHandoff` writes a `Checkpoint`, it
  copies the open window's `Roles` onto the new `Checkpoint` and clears `cursor().InFlight` in `clearTask` /
  `clearHandoff`.
- **Always-on stream usage collection in `callHarness`:** In `internal/orchestrate/lane.go`, always wrap the adapter's
  `Stdout`/`Stderr` with `logWriter` whenever `narratorFor(t.adapter, req.Dir)` is non-nil, even when
  `l.r.opts.Observer == nil`. A `logWriter` is still built when an observer exists without a narrator, so live log
  events keep working. In `logWriter.emit`, send events through a `notify` helper that returns early when
  `w.runner.opts.Observer == nil`, while always forwarding `note.Usage != nil` to
  `w.activeLane().addRoleUsage(w.role, *note.Usage)`.
- **Turn duration per role:** In `callHarness`, measure wall-clock turn duration (`l.r.opts.Now().Sub(turnStarted)`)
  around the adapter's `Run`, which covers headless and Herdr-wrapped adapters alike, and record that duration against
  the active role (`t.role`) via `l.addRoleDuration(t.role, turnDuration)`. This guarantees every worker and reviewer
  turn records accurate active timing even when a harness or interactive terminal does not emit token usage events.
- **Preserving role usage across parallel lane landing:** In `laneTotals` (`internal/orchestrate/group.go`), merge
  `cp.Roles` (and any uncheckpointed `saved.InFlight`) across all checkpoints in the lane worktree. `addTotals` also
  merges role maps so a conflict integration round keeps them, and `saveCheckpoint` writes `totals.roles` onto the
  landed `phase` checkpoint on the parent `Run`.

### 2. Telemetry rollups and per-lane review verdicts in `internal/watch` and `internal/feed`

#### Per-lane review verdicts in `internal/watch`

Extend `watch.Load` (`internal/watch/watch.go`) so each `watch.Lane` carries its own `Review *ReviewSummary`:

- Review files in the run directory follow the naming pattern `review-p<phase>-t<task>-r<round>-<reviewer>.md` and
  `handoff-p<phase>-r<round>-<reviewer>.md`.
- Add a helper in `internal/watch/watch.go` that finds the newest review/handoff markdown file for a given phase number
  (`review-p<phase>-*.md` or `handoff-p<phase>-*.md`) and parses its `Verdict`, `Blockers`, and `Nits`, populating
  `watch.Lane.Review`.

#### Unified `Usage` schema in `internal/feed`

Add `Usage` to `internal/feed/feed.go`:

```go
type Usage struct {
	DurationSeconds int64   `json:"duration_seconds"`
	CostUSD         float64 `json:"cost_usd"`
	HasCost         bool    `json:"has_cost"`
	InputTokens     int     `json:"input_tokens"`
	OutputTokens    int     `json:"output_tokens"`
	CacheReadTokens int     `json:"cache_read_tokens"`
}
```

Attach `Usage` across the feed hierarchy:

- **`feed.Run`:** Keep `ElapsedSeconds` (wall-clock span from `Started` to `Updated`) and `CostUSD` for backward
  compatibility, and add `Usage Usage` (`json:"usage"`) containing the summed active duration (`DurationSeconds`),
  `CostUSD`, `HasCost`, `InputTokens`, `OutputTokens`, and `CacheReadTokens` across all landed `run.Checkpoints`, all
  unlanded `lane.Checkpoints`, and all active `InFlight` cursors.
- **`feed.Phase`:** Add `Usage *Usage` (`json:"usage,omitempty"`), omitted when all fields are zero. Computed by summing
  all checkpoints matching `cp.Phase == phase.Number` (from `run.Checkpoints` and unlanded `lane.Checkpoints`) plus any
  `InFlight` usage for that phase. Also populate `Phase.Roles` with per-role `Usage` for that phase.
- **`feed.Lane`:** Add `Usage *Usage` (`json:"usage,omitempty"`) and `Review *Review` (`json:"review,omitempty"`).
  Populate each `Role` in `Lane.Roles` with its phase-scoped `Usage *Usage`.
- **`feed.Role`:** Add `Usage *Usage` (`json:"usage,omitempty"`). On `Run.Roles`, `Role.Usage` holds the run-wide total
  for that role name across all phases; on `Phase.Roles` and `Lane.Roles`, `Role.Usage` holds the phase-scoped total for
  that role.

### 3. Unified Herdr panel layout and visual cleanup in `internal/herdr/mod/`

Update `internal/herdr/mod/panel.js` (keeping the 8-file layout in `internal/herdr/mod/`) to replace the three stacked
cards with one unified view per change:

```text
┌──────────────────────────────────────────────────────────────────────────┐
│ [Project header: repo name · change count · filter / compact switcher]   │
├──────────────────────────────────────────────────────────────────────────┤
│ Fix the open findings from security audit 2               [implementing] │
│ fix-security-audit-2 · ● running                            [Design] [▸] │
│ ▰▰▰▰▰▰▰▰▰▰▰▰▰▱▱▱▱▱▱▱▱▱▱▱▱▱▱▱▱▱▱▱▱▱▱  60/115                              │
│                                                                          │
│ ⏱ 42m active (27h wall) · 1.4M in / 198k out · $0.95 · gv/fix-sec… [WT] │
│ Lineup: worker deepseek-v4p1-flash · reviewer glm-5p3-flash              │
│                                                                          │
│ ▸ ✓ Phases 1–13 · 53/53 tasks · 31m · 980k tok · $0.68 · 2 unlanded      │
│                                                                          │
│ ┌─ ● Phase 14: Policy submodules, modes, and sensitive paths ──────────┐ │
│ │ 2/3 · r2/3 · 6m 12s · 240k tok · $0.14   [verify passed] [approved]  │ │
│ │ Add `.mailmap` and `.git-blame-ignore-revs` to `Locked.Sensitive…`   │ │
│ │ [● Worker idle · 4m · 160k · $0.09 ★] [● Reviewer 1 · 2m · 80k · $0.05]│
│ └──────────────────────────────────────────────────────────────────────┘ │
│                                                                          │
│ ▸ ✓ Phase 15: Report rule reasons, CSV, and blocks · 3/3 · 2m · $0.04   │
│                                                                          │
│ ┌─ ● Phase 16: GitHub comment and label writes ────────────────────────┐ │
│ │ 0/3 · r1/3 · 1m 40s · 85k tok · $0.05                     [Worktree] │ │
│ │ When the comment search is truncated with no match, walk back from…  │ │
│ │ [● Worker working · 1m · 62k · $0.04 ★] [● Reviewer 1 running · 23s] │ │
│ └──────────────────────────────────────────────────────────────────────┘ │
│                                                                          │
│ ▸ ○ Phases 18–35 · 0/42 tasks                                            │
└──────────────────────────────────────────────────────────────────────────┘
```

Key design rules in `panel.js`:

1. **Single-change vs multi-change top bar:**
   - When `visible.length === 1`, omit the top change-list `row()` card completely and render the unified change card
     directly.
   - When `visible.length > 1`, render a compact horizontal selector bar (or compact single-line rows) above the
     selected change card so switching changes remains one click without repeating the full card header twice.
2. **Unified card header and telemetry strip:**
   - Combine the change title, slug, lifecycle pill (`implementing`), run status dot (`● running` / `● stopped`),
     document buttons (**Design**, **Handoff**, **Proposal**), primary **Run / Resume** action button, and segmented
     phase progress bar into one header block.
   - Directly below the progress bar, render the run alert banner (when stopped or blocked) and a compact telemetry
     strip when `change.run` is present:
     - Active duration (`formatDuration(run.usage.duration_seconds)`) plus wall-clock time in muted text when it differs
       substantially (`42m active · 27h 45m wall`), or elapsed time when active duration is zero.
     - Token summary (`formatTokens(input + output)` or `1.4M in / 198k out` when tokens > 0).
     - Cost summary (`$0.95` when `has_cost || cost_usd > 0`).
     - Branch name (`gv/fix-security-audit-2`) and a quiet `Worktree` link on the right.
     - Sequential runs (no parallel `lanes`) keep their `rX/Y`, `verify`, and `review` pills in this strip; parallel
       runs move `verify`, `review`, and `rX/Y` into each active phase card.
3. **Single ordered phase stream with contiguous folding:**
   - Merge `change.phases` and `change.run.lanes` by phase number into one ascending list (`1..N`).
   - Classify each phase into one of three display states:
     - **Completed:** its lane is `done`, its lane has finished all its tasks and is not blocked, or every design task
       is done. Phase entries carry task counts, not their own status, so completion comes from the lane and task
       counts.
     - **Active / Blocked:** The phase has an in-progress or blocked lane (`tasks_done < tasks_total` or
       `lane.blocked`), or—in a sequential run—matches `run.phase` while the run is active/stopped. A stopped lane or
       pending role is treated as blocked.
     - **Queued / Pending:** Any remaining phase with `0` tasks done and not active.
   - Walk phases in ascending order (`1..N`) and group any contiguous run of **Completed** phases into a single
     collapsible summary row (`✓ Phases 1–13 · 53/53 tasks · 31m · 980k tok · $0.68`, plus `· N unlanded` if any
     completed lane in the group has not landed yet). Clicking the summary toggles expansion (`ui.expandedDoneGroups`
     keyed by `${slug}:${firstPhase}-${lastPhase}`).
   - Render each **Active / Blocked** phase inline at its natural position as a rich phase card (incorporating its lane
     data if parallel, or the active sequential cursor data if sequential).
   - Group any contiguous run of **Queued** phases into a collapsible summary row (`○ Phases 18–35 · 0/42 tasks`).
4. **Deduplicated phase titles:**
   - Add `cleanPhaseTitle(phase)` in `panel.js` that strips any leading `^Phase\s+\d+\s*[:—–-]\s*` from `phase.name`,
     then format prominently as `Phase ${phase.number}: ${cleanTitle}` on active cards and
     `${phase.number}  ${cleanTitle}` on expanded compact rows so `Phase N` never appears twice.
5. **Phase card and agent pill refinements:**
   - **Phase card header:** Shows status dot + `Phase N: <Title>`, and on the right: `done/total`, `rX/Y`, phase
     telemetry (`duration · tokens · $cost`), per-lane `verify` pill, per-lane `review` pill, and a subtle `Worktree`
     link when the lane has its own worktree.
   - **Terminal matching for completed lanes:** In `matchTerminal()`, do not attach active working status to a phase
     that has already completed all tasks (`tasks_done >= tasks_total` and not blocked).
   - **Agent pills without nested `pinned` sub-buttons:** Replace the nested `pinButton()` box inside `agentPill()` with
     a single clean pill showing:
     - Status dot + role label (`Worker`, `Reviewer 1`) + model override (if non-default) + status word (`working`,
       `running`, `idle`, `queued`).
     - Agent telemetry (`· 4m 12s · 160k tok · $0.09` when non-zero).
     - A compact pin toggle glyph (`★` when pinned, `☆` subtle on the right edge) and an accent border when pinned,
       clicking the glyph toggles pin state while clicking the pill body focuses the agent's terminal.

### Rejected options

- **Computing telemetry in `panel.js` by reading `state.json` directly:** Rejected because `panel.js` runs in Herdr's
  sandboxed mod runtime and receives `good-vibes status --json` over the CLI bridge. Computing rollups in
  `internal/feed` keeps `status --json` self-contained and tested in Go.
- **Keeping the phase plan card and the run lanes card separate:** Rejected because any multi-phase run forces the user
  to cross-reference two lists of the same phases and scroll past the plan card to reach live agent status.

## Verification

- All existing and new unit tests and linters pass (`go test ./...`, `good-vibes check`).
- **Orchestrator per-role and in-flight usage:**
  - Running a multi-turn task (worker + reviewers) with `Observer == nil` (plain/Herdr mode) still parses stream
    `UsageNote` events and records `DurationMS`, `InputTokens`, `OutputTokens`, `CacheReadTokens`, and `CostUSD` on both
    the task `Checkpoint` and `Checkpoint.Roles["worker"]` / `Checkpoint.Roles["reviewer-1"]`.
  - After a single turn completes inside an unapproved task, `state.json` persists `Cursor.InFlight` with the turn's
    duration, tokens, cost, and per-role breakdown; once the task checkpoints, `Cursor.InFlight` is cleared and folded
    into `Checkpoints`.
  - When a parallel lane lands via `landLane`, the resulting `phase` checkpoint on the parent `Run` preserves the merged
    `Roles` map from the lane's checkpoints.
- **Status feed rollups and lane reviews:**
  - `feed.Build` populates `Run.Usage`, `Phase.Usage`, `Lane.Usage`, and `Role.Usage` (both run-wide on `Run.Roles` and
    phase-scoped on `Phase.Roles` / `Lane.Roles`), and populates `Lane.Review` from the newest `review-p<phase>-*.md`
    file for that lane.
  - `internal/feed/testdata/document.golden.json` reflects the new `usage` and `review` fields.
- **Herdr panel layout and folding:**
  - With 1 change in the project, the panel renders a single unified card (no duplicate top change-list card, no
    separate `Run` card).
  - With 35 phases where Phases 1–13 and 15 are complete (and Phases 12–13 are unlanded parallel lanes at `3/3`), Phase
    14 (`2/3`) and Phases 16–17 (`0/3`) are active, and Phases 18–35 are untouched:
    - Phases 1–13 fold into one summary row (`✓ Phases 1–13 · ... · 2 unlanded`).
    - Phase 14 expands inline as an active phase card.
    - Phase 15 folds into `✓ Phase 15 · 3/3 tasks · ...`.
    - Phases 16 and 17 expand inline in ascending phase order (`14`, then `16`, then `17`).
    - Phases 18–35 fold into `○ Phases 18–35 · 0/42 tasks`.
  - Phase titles starting with `Phase N:` render once without `N Phase N:` duplication.
  - Agent pills show role status and telemetry with a compact `★`/`☆` pin toggle instead of a nested `pinned` button
    box.

## Risks

- **Older `state.json` files without `roles` or `in_flight`:** Existing runs on disk will have checkpoints with
  task-level `duration_ms`, `cost_usd`, and token fields, but empty `roles` maps. `feed.Build` must still populate
  `Run.Usage`, `Phase.Usage`, and `Lane.Usage` from the checkpoint-level fields even when `cp.Roles` is empty, omitting
  `Role.Usage` gracefully when zero.
- **Run-wide role usage repeats across parallel lanes:** `Role.Usage` on `Run.Roles` is the run-wide total for a role
  name, so two lanes with a `worker` slot carry the same total. The panel must use `Lane.Roles` or `Phase.Roles` for
  per-agent telemetry.
- **Live spend differs from checkpoint spend:** `Run.Usage.CostUSD` includes open in-flight windows, while the
  backward-compatible `Run.CostUSD` still sums checkpoints only. The two can disagree mid-task; `Run.Usage` is the live
  number.
- **Herdr mod file count and bundle check:** `internal/herdr/install_test.go` checks the embedded file count (`8`) and
  runs `herdr-app check` when installed. Keeping all panel changes inside the existing `internal/herdr/mod/*.js` files
  preserves the manifest and test invariants.
- **No automated panel layout tests:** the mod has no JavaScript unit tests, and `herdr-app check` does not evaluate
  layout, paint, wrapping, or asynchronous states. Folding and telemetry layout need a manual look against a real
  parallel run.

## TODO

### Phase 1: Per-role and in-flight usage tracking in orchestrate

- [x] Add `UsageTotals` and `RoleUsage` to `internal/orchestrate/state.go`, add `Roles map[string]RoleUsage` to
      `Checkpoint`, and add `InFlight *UsageTotals` to `Cursor`.
- [x] Update `internal/orchestrate/task_totals.go` and `internal/orchestrate/lane.go` so `callHarness` always attaches
      `logWriter` for usage collection (even when `Observer == nil`), measures wall-clock turn duration per role,
      updates `Cursor.InFlight` on each turn, and writes `Roles` onto task and handoff checkpoints before clearing
      `InFlight`.
- [x] Update `laneTotals` in `internal/orchestrate/group.go` to merge per-role usage when folding a parallel lane's
      checkpoints into the parent `Run`, and add unit tests in `internal/orchestrate/` covering plain-mode usage
      capture, in-flight persistence, and parallel lane role folding.

### Phase 2: Feed telemetry rollups and per-lane review verdicts

- [x] Extend `watch.Load` in `internal/watch/watch.go` (and tests in `internal/watch/watch_test.go`) to resolve the
      newest `review-p<phase>-*.md` or `handoff-p<phase>-*.md` per parallel lane onto `watch.Lane.Review`.
- [x] Add `feed.Usage` to `internal/feed/feed.go` and populate `Run.Usage`, `Phase.Usage`, `Lane.Usage`, `Lane.Review`,
      and `Role.Usage` (run-wide on `Run.Roles` and phase-scoped on `Phase.Roles` and `Lane.Roles`) from landed
      checkpoints, unlanded lane checkpoints, and `InFlight` cursors.
- [x] Update `internal/feed/feed_test.go` and `internal/feed/testdata/` fixtures (`state.json` and
      `document.golden.json`) to verify run, phase, lane, and role telemetry rollups and per-lane review verdicts.

### Phase 3: Unified Herdr panel, inline phase stream, and telemetry UI

- [x] Refactor `internal/herdr/mod/panel.js` to render a single unified card when one change is visible (and a compact
      switcher when multiple changes exist), combining the change header, action buttons, segmented bar, alert banner,
      and run telemetry strip (`active` + `wall` time, tokens, cost, branch, and worktree link).
- [x] Replace the separate `phasePlan` and `laneRows` sections in `internal/herdr/mod/panel.js` with a single
      ascending-order phase stream that folds any contiguous completed phases (including completed unlanded lanes with
      an `unlanded` note) and contiguous queued phases into expandable summary rows while rendering active/blocked
      phases inline as phase cards with deduplicated `Phase N:` titles, phase telemetry, and per-lane verify/review
      pills.
- [x] Redesign `agentPill` in `internal/herdr/mod/panel.js` to display per-agent duration, token, and cost telemetry and
      replace the nested `pin`/`pinned` button box with a compact `★`/`☆` pin toggle and pinned border treatment.
- [x] Docs: update `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md` for the unified Herdr panel layout
      and run/phase/agent telemetry, and run `good-vibes docs lint`.
