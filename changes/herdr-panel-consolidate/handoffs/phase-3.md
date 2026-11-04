# Handoff: Phase 3 — Unified Herdr panel, inline phase stream, and telemetry UI

## Done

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
  - Active/blocked phases render inline as cards in phase order with deduplicated `Phase N: Title`, tasks, round,
    phase telemetry, per-lane verify and review pills, lane worktree, task text, and agent pills.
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
  - `docs/reference/commands.md` was also updated because its `status --json` schema sample was invalidated; it now shows
    run, phase, lane, and role usage plus lane reviews.
  - Regenerated `docs/llms.txt`.

## Deviations

- The design's completed rule referenced `phase.status === "done"`, but feed phase entries have no status. Classification
  uses lane status, task counts, and the sequential run phase. The design rule was corrected.
- `Run`/`Resume` lives in the header, and **Resume** also appears in the alert banner because the existing banner helper
  places it there. That is a deliberate duplicate from the current helpers; a later pass could keep only one.
- The phase stream uses phase-scoped `change.phases[].roles` for agent telemetry instead of `run.roles`, avoiding the
  repeated run-wide role totals across parallel lanes.
- Completed and queued group expansion uses two sets (`expandedDoneGroups`, `expandedQueuedGroups`) keyed by slug and
  range. The design only named the completed set.
- The design's "do not match working terminals to completed phases" guard is structural: completed phases fold into
  compact rows and never build agent entries, so `matchTerminal` is not called for them.
- The **Proposal** button was added through `changeDocumentButtons`, so `actions.js` changed alongside `panel.js`.
- `docs/reference/commands.md` was outside the two docs the task named, but leaving the `status --json` reference stale
  would have been wrong.

## Open issues

- There are no JavaScript unit tests for the mod. Validation is `herdr-app check` through
  `go test ./internal/herdr/`, which does not check layout, paint, deferred slots, nested views, wrapping, or
  asynchronous states. A person should open the installed panel against a real parallel run, especially at narrow widths
  and with a long completed range expanded.
- **Resume** can appear twice: once in the header and once in the alert banner.
- Expanded group state lives on the view instance, so it resets when the panel reopens.
- Very long agent telemetry widens pills; rows wrap, but individual pills do not truncate.
- `Run.Roles` role usage is still run-wide by role name. The panel now reads phase-scoped roles for pills; any other
  consumer should do the same.
- `Run.Usage.CostUSD` includes in-flight spend, while `Run.CostUSD` remains checkpoint-only.
- `good-vibes watch` and the terminal dashboard were intentionally left unchanged; only the Herdr panel and
  `status --json` gained the new telemetry.

## Files touched

- `internal/herdr/mod/panel.js`
- `internal/herdr/mod/actions.js`
- `docs/guides/herdr.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/llms.txt`

## Next-phase notes

- This was the last implementation phase. Close-out should call out that the panel's visual behavior is validated only by
  `herdr-app check` plus manual inspection, not by automated UI tests.
- The feed contract for the panel is `run.usage`, `change.phases[].usage`, `run.lanes[].usage`, `run.lanes[].review`,
  and the `roles[]` arrays on the run, each phase, and each lane. `version` stays `1`; the additions are non-breaking.
- The mod still embeds exactly 8 files, so `internal/herdr/install_test.go` is unchanged.
- Keep using phase or lane roles for per-agent numbers; run-wide roles repeat across parallel lanes.
- Docs in this change were verified with `good-vibes docs lint` and `good-vibes check`; both are clean.

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9, task-10
- Verify: passed
- Rounds used: 1 of 2
