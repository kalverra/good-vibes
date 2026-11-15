# Task 4 handoff

## Done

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

- None.

## Open issues

- The design's real-Herdr screenshot and interaction pass is still outstanding. The docs describe the behavior the
  model-rendered tests pin, not a captured app frame.
- `u` is still shown in the hosted wide footer and hidden in every compact footer, matching the headless rule.

## Next-phase notes

- Keep the two dashboard paths distinct in later edits: hosted mode has no Live Inspector, Focus Mode, pin star, or
  numeric hotkey, while headless and multiplexer runs keep all of them.
- The failure fallback is deliberate: a wall that cannot open leaves `HostedAgents` true, so the dashboard stays
  status-only and the agents remain available as sub-agents in Herdr. Do not describe a failed wall as falling back to
  the inspector.
