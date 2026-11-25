## Done

- The Herdr stop banner now reads `run.blocker` first, falls back to the first lane blocker, then to the existing live
  agent and cleaned stop-reason path. It shows the role, phase and task, agent name, and the full question and remedy as
  wrapped text.
- **Open <role>** matches the agent by name and lane-qualified role, uses `terminal.show` for a native pane, and
  `terminal.peek` for a sub-agent without one. **Resume** keeps the existing idle-shell-or-new-tab behavior and exact
  feed command.
- Saved blockers now highlight the matching phase card and agent pill, and lane-qualified roles read `Worker` or
  `Reviewer N` instead of their `-p<n>` suffix.
- Desktop OSC 7501 and multiplexer stop notifications use the concise question from the saved blocker, including a
  repeated hosted block that preserves an earlier question.
- Added mod-driver coverage for blocker-first rendering, lane blockers, native-pane show, sub-agent peek, legacy
  fallback, headless resume without an agent, and wrapped text. Ran `herdr-app check` and a disposable hosted recovery
  pass in the running app.

## Deviations

- The manual pass could not click the rendered buttons: macOS `osascript` has no assistive access to Herdr. It instead
  ran the same recovery through Herdr's API (`terminal.peek` on the blocked agent and the feed's resume command in the
  run terminal), and the mod driver covers both Open choices and Resume. The app screenshot confirmed the live banner.

## Open issues

- The feed's resume command does not include `--no-pick`, so pressing **Resume** on a stopped run opens the start screen
  before continuing. That is the existing feed and panel behavior this task preserved, not a regression.
- The real hosted pass used an opencode worker that wrote an explicit request and ended idle. A hosted blocked pane
  (prompt still in flight, `Pending` set) was covered by the existing orchestrate tests, not by a second manual run.

## Next-phase notes

- The panel's stop banner is now the one place to extend recovery actions. Its helpers are `resolvedBlocker`,
  `blockerTerminal`, `blockerRoleParts`, `blockerMeta`, and `openTerminal` in `internal/herdr/mod/panel.js`.
- `internal/herdr/mod_panel_test.go` loads the real `panel.js` under stubbed Herdr and GPUI modules. It calls
  `stopBanner` directly and clicks by element id, so keep button ids stable when changing labels.
- The architecture's **Cross-cutting concerns** prose budget is exactly full after the Herdr integration amendment. Future
  prose there needs to trim an existing line.
- Closeout should mention that the panel fallback action is now **Open** (native pane or peek) rather than **Peek**, and
  that the embedded mod check requires `node` and `herdr-app` on `PATH` to run rather than skip.

## Commit

Open and resume from the Herdr stop banner

The hosted stop banner inferred its role from stop text and truncated the one message that mattered. Read the saved
blocker from the feed, wrap its question and remedy, and give the banner Open and Resume actions so a person can reach
the exact agent and continue the run without copying a command.
