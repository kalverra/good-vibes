---
slug: herdr-panel-consolidate
run: 20261104-011729-herdr-panel-consolidate
outcome: done
generated: 2026-11-04T02:12:45Z
---

# Run summary: herdr-panel-consolidate

## Outcome

- Status: done
- Branch: herdr-panel-consolidate
- Final verdict: no final review

## Totals

- Tasks: 10 of 10
- Phases: 3
- Checkpoints: 10
- Duration: 27m24s
- Cost: $—
- Input tokens: 0
- Output tokens: 0
- Cache read tokens: 0

## Phases

### Phase 1: Per-role and in-flight usage tracking in orchestrate

Tasks:

- [x] Add `UsageTotals` and `RoleUsage` to `internal/orchestrate/state.go`, add `Roles map[string]RoleUsage` to
      `Checkpoint`, and add `InFlight *UsageTotals` to `Cursor`.
- [x] Update `internal/orchestrate/task_totals.go` and `internal/orchestrate/lane.go` so `callHarness` always attaches
      `logWriter` for usage collection (even when `Observer == nil`), measures wall-clock turn duration per role,
      updates `Cursor.InFlight` on each turn, and writes `Roles` onto task and handoff checkpoints before clearing
      `InFlight`.
- [x] Update `laneTotals` in `internal/orchestrate/group.go` to merge per-role usage when folding a parallel lane's
      checkpoints into the parent `Run`, and add unit tests in `internal/orchestrate/` covering plain-mode usage
      capture, in-flight persistence, and parallel lane role folding.

Phase totals: 3 checkpoints, 12m52s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

- Added `UsageTotals` and `RoleUsage` to `internal/orchestrate/state.go`, plus `Checkpoint.Roles`
  (`json:"roles,omitempty"`) and `Cursor.InFlight` (`json:"in_flight,omitempty"`). The existing checkpoint totals
  (`DurationMS`, `CostUSD`, `HasCost`, and the three token fields) are unchanged, so older `state.json` files still
  read.
- Open task and handoff windows now write a live `Cursor.InFlight`:
  - `beginTask` and `beginHandoff` install a fresh `UsageTotals`.
  - `clearTask` and `clearHandoff` clear it.
  - `addRoleUsage` folds stream usage into the active window, the in-flight aggregate, and the per-role map.
  - `addRoleDuration` records each turn's wall-clock time in the in-flight aggregate and role map.
- `callHarness` now attaches `logWriter` whenever the adapter has a narrator, even with `Observer == nil` (plain mode
  and Herdr panes). Reviewers collect usage too because their streams are now wrapped. An observer without a narrator
  still gets a `logWriter` for live log events.
- `logWriter.emit` always applies usage deltas but sends session, log, and usage events only through a `notify` helper
  that checks for an observer.
- Task checkpoints (`approve`), phase-review fix checkpoints (`checkpointPhaseFix`), and handoff folding
  (`checkpointHandoff`) now copy the open window's `Roles`. Handoff roles are merged into the phase's last checkpoint
  instead of replacing the task's roles.
- Parallel lane landing keeps the breakdown:
  - `laneTotals` merges `Checkpoint.Roles` and any uncheckpointed `saved.InFlight` totals.
  - `addTotals` merges role maps for conflict integration rounds.
  - `saveCheckpoint` writes `totals.roles` onto the landed `phase` checkpoint.
- `cloneLaneState` deep-copies checkpoint `Roles` maps and `InFlight` so a saved lane snapshot never shares a map with
  the live lane.
- Tests:
  - `internal/orchestrate/usage_test.go` covers plain-mode worker and reviewer usage (`Observer == nil`), in-flight
    persistence to `state.json` before a checkpoint, clearing after approval, and parallel lane usage landing on
    `phase-2`/`phase-3`.
  - `internal/orchestrate/lane_totals_internal_test.go` covers checkpoint plus in-flight role folding and `addTotals`
    merging.
  - `fakeHarness` can emit reviewer usage via `reviewerUsage`, and `startRunProfile` now writes to a mutex-safe buffer
    so parallel lanes do not race on the shared output.

### Phase 2: Feed telemetry rollups and per-lane review verdicts

Tasks:

- [x] Extend `watch.Load` in `internal/watch/watch.go` (and tests in `internal/watch/watch_test.go`) to resolve the
      newest `review-p<phase>-*.md` or `handoff-p<phase>-*.md` per parallel lane onto `watch.Lane.Review`.
- [x] Add `feed.Usage` to `internal/feed/feed.go` and populate `Run.Usage`, `Phase.Usage`, `Lane.Usage`, `Lane.Review`,
      and `Role.Usage` (run-wide on `Run.Roles` and phase-scoped on `Phase.Roles` and `Lane.Roles`) from landed
      checkpoints, unlanded lane checkpoints, and `InFlight` cursors.
- [x] Update `internal/feed/feed_test.go` and `internal/feed/testdata/` fixtures (`state.json` and
      `document.golden.json`) to verify run, phase, lane, and role telemetry rollups and per-lane review verdicts.

Phase totals: 3 checkpoints, 5m12s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-4, task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

- `watch.Load` now resolves a per-lane review:
  - Added `Lane.Review *Review` to `internal/watch`.
  - `loadLaneReview` finds the newest `review-p<phase>-*.md` or `handoff-p<phase>-*.md` file for the lane's phase. The
    phase prefix includes the trailing hyphen, so phase 1 cannot match phase 11.
  - Verdict parsing moved into `parseReview`, shared by the run-wide and per-lane paths. A broken file still sets
    `Broken` instead of failing the load.
  - The run-wide `Snapshot.Review` still picks the newest review file overall.
- The feed now carries telemetry at every level:
  - Added `feed.Usage` with active seconds, cost, `has_cost`, and input/output/cache-read tokens.
  - `Run.Usage` sums landed `run.Checkpoints`, unlanded lane checkpoints, and open `InFlight` windows. Landed lane
    source checkpoints are skipped because they are already folded into the run.
  - `Phase.Usage` sums checkpoints for that phase plus that phase's in-flight window.
  - `Lane.Usage` sums the lane's own checkpoints plus its open window. A landed lane's own checkpoints produce the same
    total as the landed phase checkpoint.
  - `Role.Usage` is attached on `Run.Roles` (run-wide by role name), `Phase.Roles` (phase-scoped), and `Lane.Roles`
    (lane-scoped).
  - Added `Phase.Roles` and `Lane.Roles`, since those fields did not exist. They carry the lineup with usage attached.
  - Added `Lane.Review`, converted from `watch.Lane.Review`.
  - `Run.CostUSD` and `ElapsedSeconds` stay in place for backward compatibility.
- Tests and fixtures:
  - Enriched `running-change/state.json` with checkpoint tokens, role splits, and an `in_flight` window; enriched
    `done-change/state.json` with a landed checkpoint's tokens and roles; kept `stopped-change` without roles to cover
    the old-run fallback.
  - Added `handoff-p3-r1-1.md` so phase 3's lane resolves a handoff review.
  - Added `TestBuildTelemetryRollups` covering run, phase, lane, role, landed-checkpoint, in-flight, and missing-roles
    cases, plus both review file patterns.
  - Pinned fixture run-file mod times so `newest` resolves deterministically and the golden stays stable.
  - Regenerated `document.golden.json`.

### Phase 3: Unified Herdr panel, inline phase stream, and telemetry UI

Tasks:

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

Phase totals: 4 checkpoints, 9m21s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-7, task-8, task-9, task-10 Review fixes: 0 Integration checks: 0

#### Done

- Replaced the stacked change list, plan card, and run card with one unified change card:
  - A project with one change renders the card directly. More than one change gets a compact switcher strip of slug and
    run status.
  - The header combines the title, slug, lifecycle pill, run status, **Proposal**, **Design**, **Handoff**,
    **Run**/**Resume**, and the segmented phase bar with `done/total`.
  - The telemetry strip shows active time and wall-clock time when they differ, input/output tokens, live spend, branch,
    and the main **Worktree** button.
  - A stopped or blocked run shows the alert banner between the progress bar and the strip.
  - Sequential runs keep round, verify, and review pills in the strip.
- Replaced `phasePlan` and `laneRows` with one ascending phase stream:
  - `phaseEntries` merges design phases and run lanes by number.
  - `phaseState` classifies each phase as completed, queued, or active/blocked from lane status, task counts, and the
    sequential run position.
  - Contiguous completed phases fold into `✓ Phases N–M · tasks · duration · tokens · cost`, with `N unlanded` when a
    finished lane has not landed. Contiguous queued phases fold into `○ Phases N–M · done/total tasks`.
  - Completed and queued summaries expand into compact phase rows, keyed by `${slug}:${first}-${last}`.
  - Active/blocked phases render inline as cards in phase order with deduplicated `Phase N: Title`, tasks, round, phase
    telemetry, per-lane verify and review pills, lane worktree, task text, and agent pills.
  - A completed lane waiting to land is treated as completed, never as an active card.
  - Removed the lane sort by status rank, the separate queued-lane footer, and the sequential team rows.
- Redesigned `agentPill`:
  - Role, model override, status dot and word, and per-agent time, tokens, and spend from the phase-scoped role usage.
  - A `★`/`☆` glyph toggles the pin; the pinned pill gets an accent border. The pill body still peeks at the terminal.
  - Fixed the old bug where the pin set was treated as a boolean and every live agent read as pinned.
- Added the **Proposal** document button to the change actions.
- Docs:
  - `docs/guides/herdr.md` now describes the unified card, telemetry strip, alert banner, phase stream, agent pills, and
    the updated actions and worktree controls.
  - `docs/concepts/orchestrated-runs.md` documents `Checkpoint.Roles`, `Cursor.InFlight`, plain-mode usage capture,
    per-turn role timing, handoff and landing role merging, and the telemetry in the panel and `status --json`.
  - `docs/reference/commands.md` was also updated because its `status --json` schema sample was invalidated; it now
    shows run, phase, lane, and role usage plus lane reviews.
  - Regenerated `docs/llms.txt`.

## Final gate

- Rounds used: 0
- Final verify: passed
- Open blockers: none

## Open nits

None.
