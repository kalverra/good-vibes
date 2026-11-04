# Design: Compute one resume plan for the preview and the run

## Context

Three code paths work out what a resume runs today:

1. **`chooseResume`** (`internal/cli/implement.go`) loads the run, checks it is not done and has a worktree, then builds
   roles, team count, and final lineup for the preview. `savedFinalLineup` builds the final lineup.
2. **`printRunPlan`** (`internal/cli/implement.go`, the `--print --resume` branch) loads the run again and prints
   `run.Roles`, `run.Roster`, `savedFinalLineup`, and a team count of saved-then-config. It ignores `--teams`.
3. **`orchestrate.Start`** (`internal/orchestrate/run.go`) loads the run again in `resumeRun`, overlays saved settings
   with `applyRunSettings` (`state.go`), picks roles in `applyRunRoles` and `savedRoles`, and resolves the final lineup
   in `resolveFinalLineup` during `setup`.

Where they disagree:

| Rule | CLI preview | Orchestrator |
| --- | --- | --- |
| Saved worker with no harness | uses the empty saved roles; the form's `normalizeRoles` then swaps in the catalog's first harness | ignores them and uses `ResolveRoles(cfg)` |
| Roster entry for the current phase differs from `run.Roles` | the form shows the roster entry; `--no-pick` passes `run.Roles`, and `applyRunRoles` keeps it because `opts.Roles` is set | with `opts.Roles == nil`, the roster entry wins and clears worker and reviewer sessions |
| Final lineup with no saved final worker | `ResolveFinalRoles(cfg, run.Roles)` and config verify | `ResolveFinalRoles(cfg, last)` where `last` is the roster entry of the last phase with tasks; verify from saved settings |
| Team count | flag, then saved, then config | saved (only when `RunSettings.hasSettings()`), then `opts.Teams` |
| Team count in `--print` | saved, then config; flag ignored | n/a |

Constraints from the decisions in `docs/decisions/`:

- `implement-profiles`: resume prefers saved `Run.Roles` and falls back to config roles only when none were saved.
  Resume rejects agent flags and `--max-rounds`.
- `implement-preview`: an unchanged lineup keeps the saved round budget and pending conversations; a changed lineup
  clears that role's sessions.
- `phase-roster`: a resume keeps the saved roster, and boundaries follow it.
- `implement-teams-per-run`: resume order is explicit flag, then saved count, then config.
- `final-gate`: a resume keeps the saved final worker, reviewers, and verify commands. An empty final worker inherits
  the last phase's worker.

The TUI form (`internal/tui/form.go`, `roleForm`) takes the resume lineup through `PickOptions.Initial`, `Roster`,
`Final`, `Teams`, and `MaxRounds`, and returns `Selection.Roles`, `Roster`, `Final`, and `Teams`. Its resume tests in
`internal/tui/tui_test.go` (`TestRoleFormResume*`) mostly assert on rendered text.

## Approach

### The plan value

A new file, `internal/orchestrate/resume.go`, owns resume planning. It holds no runner state, so it stays clear of the
lane and usage code other changes touch.

```go
// ResumePlan is what a resume runs. The preview shows it, the form edits it,
// and Start runs it as given.
type ResumePlan struct {
	RunID       string
	Roles       Roles         // the current phase's lineup; MaxRounds always set
	Roster      []PhaseLineup // the saved roster, or the edited one
	Final       *FinalLineup  // nil when the final gate is off
	FinalVerify []string
	Teams       int           // at least 1
}

type ResumeInput struct {
	Run    *Run
	Config config.Config // the merged config for this shell
	Todo   *change.Todo  // the run's TODO; nil when it cannot be read
	Teams  int           // --teams; 0 when not set
}

func PlanResume(in ResumeInput) (ResumePlan, error)
func (s *Store) Resumable(slug, runID string) (*Run, error)
func LoadResumePlan(projectDir string, cfg config.Config, slug, runID string, teams int) (*Run, ResumePlan, error)
```

- `PlanResume` is pure: no disk, no clock. Table tests cover it directly.
- `Store.Resumable` finds the run by id or the newest, and returns the "no run to resume", "is done", and "has no
  worktree" errors that `chooseResume`, `printRunPlan`, and `resumeRun` each write today.
- `LoadResumePlan` calls `Resumable`, reads the TODO from the run's worktree change folder (falling back to the main
  tree, as `chooseResume` does now), and calls `PlanResume`. Callers use this one function.

### The rules

`PlanResume` first copies the config and calls `applyRunSettings` on the copy, so every later rule reads the run's saved
settings. Then:

1. **Roles.** Saved `Run.Roles` count only when the worker has a harness. Otherwise use `ResolveRoles(cfg)`. The round
   budget is the saved one when it is at least 1, else the config's. If the roster has an entry for `Run.Phase`, that
   entry becomes `Roles` with the same budget. **The orchestrator's rule wins on both counts.** An empty saved worker
   cannot run, so showing it was a preview bug. The roster entry is what a phase boundary would use, `phase-roster` says
   the roster is the plan, and the form already shows it. The two only differ for hand-edited or very old state.
2. **Team count.** `in.Teams` when above zero, then `Run.Settings.Teams` when above zero, then config. This is the CLI
   order and the order `implement-teams-per-run` records. The orchestrator's extra `hasSettings` gate only mattered for
   runs saved before team counts existed, which have zero anyway.
3. **Final lineup.** A saved final lineup with a worker is kept as is. Otherwise resolve it with `ResolveFinalRoles`
   from the roster entry of the last phase with tasks, falling back to the plan's `Roles` when the TODO is missing or
   that phase has no entry. **The orchestrator's rule wins.** It is what the gate runs, and it matches `final-gate`: the
   final worker inherits the last phase's worker, not whichever phase the run stopped in.
4. **Verify and gate.** `FinalVerify` comes from the overlaid config, so saved verify commands win and older runs fall
   back to config. When `FinalVerify` is empty and the final lineup has no reviewers, `Final` is nil and the gate is
   off. Today's preview read config verify for older runs even when settings were saved; that bug goes away.

### How each caller uses it

- **`--print --resume`.** `printRunPlan` calls `LoadResumePlan` with the `--teams` value and prints `plan.Roles`,
  `plan.Roster`, `plan.Final`, `plan.FinalVerify`, and `plan.Teams`. It now honors `--teams`, as the preview does.
- **Preview.** `chooseResume` calls `LoadResumePlan`. `--no-pick` and non-terminal resumes return the plan unchanged.
  The terminal path passes it to the form. `savedFinalLineup` and the teams and roles code in `chooseResume` are
  deleted.
- **TUI form.** `tui.PickOptions` gains `Plan *orchestrate.ResumePlan`, and `tui.Selection` gains the same field. On a
  resume the CLI sets `Plan` and stops setting `Initial`, `Roster`, `Final`, `Teams`, and `MaxRounds`. `newRoleForm`
  seeds its roles, roster, final row, and team count from the plan. `submit` returns a copy of the plan with the edited
  `Roles`, `Roster`, `Final`, and `Teams`. The form's look and keys do not change. Tests drive keys through `Update` and
  assert on `Selection.Plan`, not on rendered text. `ResumeInfo` stays as the position line.
- **Defaults, not locks.** The plan's values are the form's defaults. The person can change any agent, the roster, the
  final lineup, and the team count before starting. A saved agent the catalog does not list stays the default: the form
  adds it to that row's choices instead of swapping in another agent through `normalizeRoles`. The person can still pick
  a different one. `--teams` sets the default team count the form shows, and the form can change it.
- **`orchestrate.Start`.** `Options` gains `Plan *ResumePlan` and loses `Resume` and `RunID`. A non-nil `Plan` means
  resume. `Roles`, `Roster`, `Final`, and `Teams` become new-run only. `Start` returns an error when one of them is set
  with a `Plan`, so a caller cannot pass a value Start would ignore. Under the run lock, `resumeRun` reloads the run
  with `Store.Resumable(slug, plan.RunID)`, validates the plan's roles, roster, and final lineup, and copies the roster
  and final lineup onto the run. `applyRunRoles` gets one resume branch: if `plan.Roles` has the same agents as the
  saved roles (`sameAgents`), keep the saved roles and sessions; otherwise clear worker and reviewer sessions, save the
  plan's roles, and store them in the roster. `resolveFinalLineup` runs only for new runs. `plan.Teams` sets
  `cfg.Implement.Teams` and `Run.Settings.Teams`.

Callers that skip the CLI call `LoadResumePlan` and pass the plan to `Start`. No resume code path computes the plan any
other way.

One small behavior change: a resume now always saves its team count. Before, a `--no-pick` resume without `--teams`
saved nothing, so an older run kept reading config on later resumes. The terminal preview already saved it every time.

### Rejected options

- **Keep the rules in the CLI and pass the result down.** That leaves `resumeRun` and `applyRunRoles` computing their
  own answer for callers that skip the CLI, which is the bug.
- **Let `Start` recompute and compare with the plan.** Two computations stay, and the comparison needs a policy for
  every field. Running the plan as given is simpler.
- **Keep `Options.Resume` and `RunID` and build the plan in `Start` when `Plan` is nil.** That keeps two entry points.
  `LoadResumePlan` is one call for a library caller.
- **Split `roleForm` into a plan model and a view.** Worth doing, but it is a redesign the proposal rules out. Seeding
  from and returning the plan gives the tests a value to check without moving the rendering code.

## Verification

- **Table tests for `PlanResume`** cover:
  - saved roles kept;
  - saved worker with no harness falls back to config;
  - saved budget below 1 takes config's;
  - roster entry for the current phase replaces saved roles;
  - phase with no roster entry keeps saved roles;
  - teams from the flag, from saved, and from config;
  - saved final lineup kept even when config changed;
  - older run with no final takes the last task phase's roster worker, not `run.Roles`;
  - missing TODO falls back to plan roles;
  - saved verify beats config verify;
  - older run without settings reads config verify;
  - gate off when there is no verify and no final reviewers;
  - final worker set in config overrides inheritance.
- **Preview equals run.** A CLI test stops a run whose roster entry for the last phase differs from `run.Roles`, with
  the final gate on and no saved final. It resumes through the preview hook, records `PickOptions.Plan`, then lets the
  run start and checks that the final worker request uses the same agent as `Plan.Final.Worker`.
- **`--no-pick` equals the preview.** For the same stopped run, `PickOptions.Plan` from a preview resume and the plan
  that reaches `Start` from `--no-pick` are equal.
- **`--print --resume --teams 2`** prints `teams 2` when the run saved 3.
- **Sessions.** An unchanged plan keeps saved sessions and the round budget (`TestRunHeadlessResumeKeepsSessions` still
  passes). An edited worker clears only worker and reviewer sessions.
- **Form.** Tests that load a plan, change the final worker, change teams with `+`, and submit, then assert the returned
  `Selection.Plan`. Esc cancels and returns no plan.
- **Start contract.** `Start` with `Plan` and `Roles` returns an error. `Start` with a plan for a run that finished
  after planning returns the "is done" error.
- **Manual check.** Stop a run in this repo with `mise run test:implement`, then compare
  `good-vibes implement <slug> --resume --print` with the resume preview and the first turn's agents.
- `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Risks

- **Overlap with `lane-ownership`.** That change edits `run.go` and `lane.go` and moves roles and adapters onto the
  lane, including `runner.roles`. This change edits `resumeRun`, `applyRunRoles`, `resolveFinalLineup`, and `Options` in
  `run.go`. Land this change first. `lane-ownership` then moves the plan's roles onto the run lane in one place, the
  resume branch of `applyRunRoles`. The run tests for resume roles catch a bad merge.
- **Overlap with `usage-rollup`.** It changes usage types in `state.go`. This change only calls `applyRunSettings` there
  and adds no fields, so the two should merge cleanly.
- **Planning before the lock.** The CLI computes the plan before `Start` takes the run lock. Another process could
  finish or change the run in between. `Start` reloads the run under the lock and rejects a done run. An edited roster
  from a stale plan would overwrite newer roster edits, which is the same race as today's `Options.Roster`.
- **TODO read for older runs.** `PlanResume` reads the TODO before `setup` validates it. If the worktree is missing, it
  falls back to the main tree, which may be behind. Only runs with no saved final worker use the TODO, and `setup` saves
  a final lineup on the first resume, so the window is one resume.
- **Saved agent missing from the catalog.** The form keeps it as the default instead of swapping. If that harness is no
  longer installed, the run fails on its first turn with the harness error. The person sees the saved agent in the form
  and can change it before starting.
- **Wider API break.** Removing `Options.Resume` and `RunID` breaks every resume test helper in
  `internal/orchestrate/run_test.go` and `internal/cli/implement_test.go`. They move to `LoadResumePlan`, which also
  puts the new path under every existing resume test.

## TODO

### Phase 1: Plan resumes in one place

- [ ] Add `internal/orchestrate/resume.go` with `ResumePlan`, `ResumeInput`, `PlanResume`, `Store.Resumable`, and
      `LoadResumePlan`, with table tests for each rule in Verification. Switch `printRunPlan`'s resume branch to
      `LoadResumePlan` so `--print --resume` shows the plan and honors `--teams`. Update the `--print` resume text in
      `docs/reference/commands.md`.
- [ ] Switch `chooseResume` to `LoadResumePlan`. Seed the preview from the plan and return it unchanged on `--no-pick`
      and non-terminal resumes. Delete `savedFinalLineup` and the CLI roles and teams code. Add CLI tests for a saved
      worker with no harness and an older run whose final worker comes from the last phase's roster entry. Update the
      resume paragraphs in `docs/concepts/orchestrated-runs.md` (start screen and final gate sections) and
      `docs/concepts/implement-sessions.md` to state the roster and final lineup rules.

### Phase 2: Edit and start a resume from the plan

- [ ] Add `Plan` to `tui.PickOptions` and `tui.Selection`. Seed `roleForm` from the plan on a resume, keep a saved agent
      the catalog does not list as the default, let the person change any agent, the roster, the final lineup, and the
      team count, and return the edited plan on submit. Rewrite the `TestRoleFormResume*` tests to assert on
      `Selection.Plan`.
- [ ] Add `Options.Plan` and remove `Options.Resume` and `RunID`. Reject new-run options alongside a plan. Reload the
      run under the lock with `Store.Resumable`, and apply the plan's roles, roster, final lineup, and teams in
      `resumeRun` and a single resume branch of `applyRunRoles`. Run `resolveFinalLineup` only for new runs. The CLI
      passes `Selection.Plan` (or the unchanged plan on `--no-pick`) straight to `Start`. Move the resume test helpers
      in `internal/orchestrate/run_test.go` and `internal/cli/implement_test.go` to `LoadResumePlan`, and add the
      preview-equals-run and Start contract tests. Note in `docs/concepts/orchestrated-runs.md` and
      `docs/reference/config.md` (`implement.teams`) that a resume defaults to the saved team count, lets the person
      change it, and always saves it.
