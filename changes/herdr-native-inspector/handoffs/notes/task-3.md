# Task 3 handoff

## Done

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

## Deviations

- None.

## Open issues

- The compact verification block shares the compact drawer budget with the Event Log. On a very short terminal the
  verification block takes priority and leaves only the Event Log divider; longer failure tails are truncated to the
  drawer budget.
- Hosted mode still records agent log entries into the bounded inspector buffers even though it never renders them. The
  buffers stay capped, so this is wasted work rather than a growth risk.
- `activeChecks` still uses the existing focused-agent and running-lane preference, so the inline hosted block shows the
  same lane's checks the headless inspector would have shown.
- The design's real-Herdr screenshot and interaction pass is still outstanding; these tests use model rendering and fake
  key events.

## Next-phase notes

- The docs task owns the dashboard updates this phase did not make: the orchestrated-run concept, command reference, and
  Herdr guide still describe only the headless Live Inspector. It also needs the implementation configuration reference
  (`runner`, `herdr.app`, and `ui` interaction), same-tab native inspection, display-failure fallback, and the unchanged
  headless Live Inspector.
- `renderMasterPane(width, height, verify)` is the shared entry point; pass `nil` for every headless layout and the
  `verifyGateBlock(width)` result for hosted wide and medium. Do not add a second plan or roster renderer.
- `renderCompact` branches internally on `HostedAgents` for the agent labels and the drawer, so any future compact
  section must keep both the headless inspector path and the hosted activity-only path working.
