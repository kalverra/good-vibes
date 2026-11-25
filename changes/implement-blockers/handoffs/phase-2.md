# Phase 2: Phase 2: Put the question and recovery action in every view

## Done

### Task 2: Resolve sequential and lane blockers in `runview`, add optional run and lane blockers to the feed without a version bump, and render question, remedy, supported open action, and resume in status, stopped reports, watch, and the dashboard. Keep old-run fallbacks and existing attach/resume semantics. Update `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, and the run-state reference; amend `ARCHITECTURE.md`'s **Storage and read models** section for the resolved blocker.

- `runview` now resolves one blocker for every reader: the sequential cursor's blocker, or the first blocked group lane
  in design order with its `-p<n>` role suffix. Each lane also carries its own resolved blocker.
- The status feed adds an optional `blocker` to the run and each lane, and the feed version stays at 9. Old runs with
  only `pending` and `stop_reason` keep the old fallback.
- `status`, the stopped-run report, `watch`, and the dashboard render the blocked role, question, remedy, next step,
  and resume command. The legacy Herdr multiplexer also gets `open: herdr agent focus <agent>`; the desktop leaves
  opening to the panel.
- The dashboard reads `EventStopped.Blocker` for live stops and falls back to the loaded run view, while its existing
  `a` attach key and resume semantics stay unchanged.
- Added `docs/reference/run-state.md` for the saved cursor and blocker, updated `docs/reference/commands.md` and
  `docs/concepts/orchestrated-runs.md`, and amended the architecture's **Storage and read models** section.

### Task 3: Make the Herdr stop banner read the feed blocker, show wrapped question and remedy, open the exact native pane or sub-agent, and resume from the same banner; use the concise blocker reason in existing desktop and multiplexer notifications. Add mod-driver coverage, run `herdr-app check`, and perform the manual hosted recovery pass. Update `docs/guides/herdr.md` and amend `ARCHITECTURE.md`'s **Herdr integration** section for the panel's open/resume recovery flow.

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

### Task 2

- The task named "the run-state reference", but no such doc existed. Added `docs/reference/run-state.md` and linked it
  from the command reference instead of expanding `commands.md` past its budget.
- `watch` now prints the resume command under a saved blocker, because the task asks for resume on every surface.

### Task 3

- The manual pass could not click the rendered buttons: macOS `osascript` has no assistive access to Herdr. It instead
  ran the same recovery through Herdr's API (`terminal.peek` on the blocked agent and the feed's resume command in the
  run terminal), and the mod driver covers both Open choices and Resume. The app screenshot confirmed the live banner.

## Open issues

### Task 2

- The Herdr panel still infers the stopped role from `run.stop_reason`; Task 3 must read `run.blocker` and each
  `lane.blocker` instead.
- `EventStopped.Blocker.Role` is the cursor's unqualified role. The dashboard qualifies it with `event.phase` when
  `event.lane > 0`; the panel must do the same.
- The documented crash window remains: a process death after consuming a request and before saving the blocker leaves
  only the generic hosted block, though the question stays in the transcript.

### Task 3

- The feed's resume command does not include `--no-pick`, so pressing **Resume** on a stopped run opens the start screen
  before continuing. That is the existing feed and panel behavior this task preserved, not a regression.
- The real hosted pass used an opencode worker that wrote an explicit request and ended idle. A hosted blocked pane
  (prompt still in flight, `Pending` set) was covered by the existing orchestrate tests, not by a second manual run.

## Next-phase notes

### Task 2

- Feed fields are `run.blocker` and `lane.blocker` with `role`, `agent`, `question`, `remedy`, `lane`, `phase`, `task`,
  and `step`. `lane` is omitted for the sequential lane, and the field is absent for an older run.
- The run-level blocker is the first blocked lane in design order, matching the existing first-stop-wins rule.
- Status and the stopped report only print the open line for the legacy multiplexer (`HERDR_ENV=1` with
  `HERDR_PANE_ID`). Desktop opening belongs to the panel.

### Task 3

- The panel's stop banner is now the one place to extend recovery actions. Its helpers are `resolvedBlocker`,
  `blockerTerminal`, `blockerRoleParts`, `blockerMeta`, and `openTerminal` in `internal/herdr/mod/panel.js`.
- `internal/herdr/mod_panel_test.go` loads the real `panel.js` under stubbed Herdr and GPUI modules. It calls
  `stopBanner` directly and clicks by element id, so keep button ids stable when changing labels.
- The architecture's **Cross-cutting concerns** prose budget is exactly full after the Herdr integration amendment. Future
  prose there needs to trim an existing line.
- Closeout should mention that the panel fallback action is now **Open** (native pane or peek) rather than **Peek**, and
  that the embedded mod check requires `node` and `herdr-app` on `PATH` to run rather than skip.

## Files touched

- `ARCHITECTURE.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/llms.txt`
- `docs/reference/commands.md`
- `docs/reference/run-state.md`
- `internal/cli/blocker.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/summary.go`
- `internal/cli/watch.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-090000-stopped-change/state.json`
- `internal/herdr/mod/panel.js`
- `internal/herdr/mod_panel_test.go`
- `internal/orchestrate/blocker.go`
- `internal/orchestrate/blocker_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/report.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/report.go`
- `internal/tui/report_test.go`
- `internal/tui/tui_test.go`
- `internal/watch/render.go`
- `internal/watch/render_test.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: lint reused, test 1m7.6s, mod 56.2s, docs 2.7s
- Rounds used: 1 of 2; verify failures: 0
