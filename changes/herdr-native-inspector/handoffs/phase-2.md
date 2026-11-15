# Phase 2: Phase 2: Render hosted run status without an empty inspector

## Done

### Task 3: Select the status-only composition for desktop Herdr through a small CLI predicate, leaving headless and legacy multiplexer dashboards unchanged. Reuse the plan, lanes, roster, gates, Event Log/Usage, responsive row budgets, and inline verification details. Scope inspector-only decorations and keys away from hosted mode. Cover target selection, wide, compact, resized, active-gate, failed-check, picker, cancellation, and completion states with rendering and interaction tests.

- `DashboardOptions.HostedAgents` selects a status-only composition. The CLI sets it through one predicate,
  `hostedAgents(cfg, environ)`, which is true only when the resolved runner is `herdr` and `herdr.Detect` reports
  `TargetCore`. Headless runs, desktop headless, plain output, and Herdr in the legacy multiplexer keep the old dashboard.
- Hosted wide and medium frames reuse `renderMasterPane` at full width: header, plan, active lanes, Roster & Gates, Event
  Log or Usage, and the shared row budgets. `renderMasterPane` now takes an optional verification block and reserves rows
  for it between the roster and the bottom drawer, so running checks keep their names, elapsed time, log filename, and
  failed tails instead of moving to an inspector that no longer exists.
- Hosted compact frames reuse `renderCompact`: the compact plan, lane rows, one-line agent list, inline verification block,
  and an activity-only drawer. No Live Inspector divider, Focus Mode minimap, or inspector scrolling appears at any size.
- Agent cards drop the pin star and numeric hotkey in hosted mode; the compact agent list does the same. Hosted keys are
  limited to `u`, `q`, and `ctrl+c`; `a`, `v`, `f`, `j`/`k`, arrows, `esc`, and `1`-`9` neither change inspector state nor
  print attach errors, and their footer hints disappear. Role picking, usage toggling, cancellation, and the completion
  hold still work.
- Tests cover the CLI boundary, wide through 40-column and 19-line layouts (including the 80x20 boundary), in-place
  resizing, active and failed checks with tails and ordering, picker delivery, cancellation, completion plus hold,
  inspector-key isolation, and decoration removal. Existing headless inspector tests are unchanged.

### Task 4: Docs: update the orchestrated-run concept, command reference, and implementation configuration reference for same-tab native inspection, the hosted dashboard's layout and key differences, display-failure fallback, and the unchanged headless Live Inspector. Align the Herdr guide's dashboard and panel instructions with the final behavior.

- `docs/concepts/orchestrated-runs.md` now separates the hosted dashboard from the headless one: the run-terminal tab and
  slot grid, the full-width plan/lanes/roster/verification/Event Log layout, the compact activity-only drawer, the
  `u`/`q`/`ctrl+c` key set, the failed-wall fallback, and the unchanged headless Live Inspector and Focus Mode.
- The same concept doc updates the run's worktree story: a current run owns no worktree space, the panel selects its tab,
  and only an older `run_tab`-less wall keeps the claimed-space lifecycle.
- `docs/reference/commands.md` gained the hosted dashboard and key differences in its dashboard section, plus the
  same-tab slot layout and display-failure fallback in the `implement` reference.
- `docs/reference/config.md` explains the `implement.ui`, `implement.runner`, and `herdr.app` interaction: when a run gets
  the status-only dashboard, when it keeps the Live Inspector, and what a failed wall does.
- `docs/guides/herdr.md` aligns the panel and layout instructions with the final behavior, including the status-only
  dashboard, its keys, the compact layout, and the fallback. `GLOSSARY.md` defines **Hosted dashboard**.

## Deviations

### Task 3

- None.

### Task 4

- None.

## Open issues

### Task 3

- The compact verification block shares the compact drawer budget with the Event Log. On a very short terminal the
  verification block takes priority and leaves only the Event Log divider; longer failure tails are truncated to the
  drawer budget.
- Hosted mode still records agent log entries into the bounded inspector buffers even though it never renders them. The
  buffers stay capped, so this is wasted work rather than a growth risk.
- `activeChecks` still uses the existing focused-agent and running-lane preference, so the inline hosted block shows the
  same lane's checks the headless inspector would have shown.
- The design's real-Herdr screenshot and interaction pass is still outstanding; these tests use model rendering and fake
  key events.

### Task 4

- The design's real-Herdr screenshot and interaction pass is still outstanding. The docs describe the behavior the
  model-rendered tests pin, not a captured app frame.
- `u` is still shown in the hosted wide footer and hidden in every compact footer, matching the headless rule.

## Next-phase notes

### Task 3

- The docs task owns the dashboard updates this phase did not make: the orchestrated-run concept, command reference, and
  Herdr guide still describe only the headless Live Inspector. It also needs the implementation configuration reference
  (`runner`, `herdr.app`, and `ui` interaction), same-tab native inspection, display-failure fallback, and the unchanged
  headless Live Inspector.
- `renderMasterPane(width, height, verify)` is the shared entry point; pass `nil` for every headless layout and the
  `verifyGateBlock(width)` result for hosted wide and medium. Do not add a second plan or roster renderer.
- `renderCompact` branches internally on `HostedAgents` for the agent labels and the drawer, so any future compact
  section must keep both the headless inspector path and the hosted activity-only path working.

### Task 4

- Keep the two dashboard paths distinct in later edits: hosted mode has no Live Inspector, Focus Mode, pin star, or
  numeric hotkey, while headless and multiplexer runs keep all of them.
- The failure fallback is deliberate: a wall that cannot open leaves `HostedAgents` true, so the dashboard stays
  status-only and the agents remain available as sub-agents in Herdr. Do not describe a failed wall as falling back to
  the inspector.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: docs reused; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
