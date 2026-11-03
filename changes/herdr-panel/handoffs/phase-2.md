# Phase 2: Richer core reports

## Done

- Added `roleBaseTeam` in `internal/runner/runner.go`. It splits a lane role such as `worker-p3` or `reviewer-2-p12`
  into its base role and its `p<n>` team marker. `rolePrefix` now calls it, so agent names are unchanged
  (`gv-w-p3-<hash>`, `gv-r1-p4-<hash>`).
- Extended the runner's `host.start` to take the role, and wired the role through `roleAdapter.ensure`. The legacy
  multiplexer host ignores it; the desktop-app host uses it.
- Core agents started by `coreHost.start` now carry:
  - `gv.role=<base role>` (`worker`, `reviewer-1`, ...)
  - `gv.change=<slug>`
  - `gv.team=p<n>` for lane roles only
- Added `Options.Change` to the runner and set it from `Options.Slug` at both orchestrate construction sites: the
  sequential runner and a group lane's runner.
- The run terminal now gets `gv.project=<absolute project dir>` beside `gv.change` and `gv.run`. `newDisplay` makes the
  project path absolute before building the display.
- Added `PhaseName`, `TaskText`, and `MaxRounds` to `herdr.Event`. Both `runner.event()` and `lane.event()` fill them
  from the run plan, the saved cursor, and the current lineup.
- Added `planPhaseName` so the display gets a phase's name from the plan with the repeated `Phase N:` prefix stripped.
- The desktop app's working status message is now `p3 Name · t2 Task text · r1/2`. It keeps the existing `clip` limit
  through `textPair` (2048 decoded bytes). The title stays `gv <slug>`, and a run before its first task still says
  `starting`.
- Tests:
  - Fake-`hc` assertions updated for sequential agents (`gv.role`, `gv.change`, no `gv.team`).
  - New fake-`hc` tests for a lane worker (`worker-p3`) and a lane reviewer (`reviewer-2-p4`) checking `gv.role`,
    `gv.team`, and `gv.change`.
  - Table test for `roleBaseTeam`, including non-numeric and trailing `-p` cases.
  - Desktop-app tests for the `gv.project` label, the richer progress message, and clipping of a long phase and task.
  - The shared `herdr.Event` fixture now carries a phase name, task text, and max rounds.

## Deviations

- The design's approach sentence said the `-p<n>` split helper is "shared with the feed". The same design's lane rules
  say the feed takes `team` from the run state's lanes without sharing new code. Those cannot both hold, so this phase
  followed the lane rules: the helper is unexported in `internal/runner`, and the feed will derive `team` from lane
  state. Both sides must emit the same `p<n>` text, which the tests pin. I corrected the approach sentence in
  `design.md`.
- The phase name is not saved on the run record. Rather than add a state field in this phase, `planPhaseName` reads the
  name from the run's display plan, which is already loaded before the first progress report. A progress report made
  before the plan loads omits the name but keeps `p<n>`, `t<n>`, and `r<n>/<max>`.
- The richer message is desktop-app only. The older multiplexer's pane label keeps the short `p<n> t<n> r<n>` form
  because that surface has an 80-character cap. I clarified this next to the status-message bullet in the design.
- `host.start` gained a `role` parameter. The alternative was to add the labels after the agent started, which would
  make them a second `hc` call and leave a window without labels. The legacy host accepts the parameter and ignores it.
- `gv.change` and `gv.team` labels are only added when non-empty; `gv.role` is always added because the runner rejects
  an empty role. Production always sets the change slug.
- No docs changed. This task names none, and the design reserves `docs/guides/herdr.md` and
  `docs/concepts/orchestrated-runs.md` for the final docs phase.

## Open issues

- The feed phase still owns saving the run terminal address (`HC_TERMINAL_ID`) in `state.json`. This phase only adds the
  `gv.project` label to the live run terminal.
- The feed must produce `team = p<n>` from the run state's lanes, not by parsing role strings. Its golden tests should
  pin the same format these labels use.
- Agents from runs started before this change have no `gv.role`, `gv.change`, or `gv.team` labels, and their run
  terminal has no `gv.project`. A restarted or resumed run gets them; the panel should treat missing labels as unknown
  rather than guessing from names.
- Agent names still carry the team suffix, but the hash changes with harness and model, so names remain unsuitable as a
  join key. The panel must use `gv.run` plus `gv.role` as the design says.
- The new `herdr.Event` fields are consumed only by the desktop-app display. The TUI and observer events already had
  equivalent phase and task fields separately.

## Files touched

- `internal/herdr/core.go`
- `internal/herdr/core_test.go`
- `internal/herdr/herdr.go`
- `internal/herdr/herdr_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/plan.go`
- `internal/orchestrate/run.go`
- `internal/runner/core.go`
- `internal/runner/core_test.go`
- `internal/runner/legacy.go`
- `internal/runner/runner.go`
- `internal/runner/runner_test.go`
- `changes/herdr-panel/design.md` (approach clarification only; no task text or checkboxes changed)
- `changes/herdr-panel/handoffs/phase-2.md`

## Next-phase notes

- Panel team rows should read `gv.role` for the row's role and `gv.team` for its group. A sequential run has no
  `gv.team`, so those agents belong in the ungrouped section.
- Use `gv.project` on live run terminals to discover projects. Other terminals may carry `gv.change` and `gv.run`
  without it, so only the run terminal is a project source.
- The format `p<n>` is shared by convention, not by code, between the runner labels and the feed. If one side changes,
  the other's tests must change with it.
- When the docs phase updates `docs/guides/herdr.md`, describe the named status message as a desktop-app behavior and
  leave the multiplexer's short label alone.
- Targeted checks for this phase: `go test ./internal/runner/ ./internal/herdr/ ./internal/orchestrate/` and
  `golangci-lint run ./internal/runner/... ./internal/herdr/... ./internal/orchestrate/...`.

## Run log

- Mode:
- Checkpoints: task-2
- Verify: passed
- Rounds used: 1 of 2
