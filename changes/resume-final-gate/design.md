# Design: Recover stopped runs past the last task

## Context

Three packages shape resume today:

- **`internal/implement`**: `Inspect` validates the change and calls `todo.Next()`. When every checkbox in `design.md`
  is ticked, `Inspect` returns `all tasks in "<slug>" are done; run good-vibes done <slug>`.
- **`internal/cli/implement.go`**: `implementFlags.impliesNewRun()` treats `--max-rounds` as a new-run-only flag
  alongside `--profile`, `--worker`, `--reviewer`, and `--no-reviewers`. `chooseResume` loads the `ResumePlan` via
  `orchestrate.LoadResumePlan`, then—unless `--no-pick` or non-interactive—calls `implement.Inspect` to build the start
  screen's `Brief`.
- **`internal/orchestrate`**: `PlanResume` (`resume.go`) computes `ResumePlan` from `run.Roles` and `run.Final`.
  `runner.applyRunRoles` (`run.go`) keeps `saved.MaxRounds` when `sameAgents(planRoles, saved)` is true, and
  `runner.finalGate` (`final.go`) compares `gate.Round > r.run.Final.MaxRounds`.
- **`internal/tui`**: `roleForm` (`form.go`) builds its phase list from `brief.Phases`, sets `ResumeInfo` (`ID`,
  `Phase`, `Task`, `Round`, `StopReason`), and opens the final-gate editor only when `opts.final != nil`.

```mermaid
flowchart LR
  CLI["cli.chooseResume"] -->|interactive| INSP["implement.Inspect"]
  INSP -->|all tasks ticked| ERR["error: all tasks are done"]
  CLI -->|"--max-rounds + --resume"| NEW["error: applies to a new run"]
  CLI -->|"--no-pick"| PLAN["orchestrate.LoadResumePlan"]
  PLAN --> START["orchestrate.Start"]
  START --> LOOP["runner.loop: gate / group"]
```

Because `chooseResume` fails inside `implement.Inspect` and CLI flag validation rejects `--max-rounds`, a run stopped in
`final-review` or parallel-group integration cannot open the resume screen or raise its round budget from the CLI.

## Approach

### Post-task resume inspection and preview

Split read-only inspection into strict start inspection and resume inspection:

```mermaid
flowchart TD
  CLI["cli.chooseResume"] --> LOAD["orchestrate.LoadResumePlan"]
  LOAD --> RUN{"run stopped in<br/>gate or group?"}
  RUN -->|no, tasks remain| INSP["implement.InspectResume"]
  RUN -->|yes, all tasks ticked| INSP
  INSP --> BRIEF["Brief: all phases for view,<br/>Done == Total, empty Next"]
  BRIEF --> FOCUS["Brief.Focus / ResumeStage"]
  FOCUS --> PREVIEW["tui.Pick: start at phase or final gate"]
```

1. **Resume brief (`internal/implement`)**: Add
   `InspectResume(store *change.Store, cfg config.Config, slug string) (*Brief, error)`. It runs `Validate` and loads
   the latest handoff, just like `Inspect`. When `todo.Next()` returns `!ok`:
   - Instead of returning the "all tasks are done" error, it fills `Brief` with `Done == Total`, all `todo.Phases` (and
     `Phase` set to the last phase with tasks, or the last phase), and an empty `Next`.
   - Update `Brief.Focus(phase, task)` so a phase number past the last phase or a task index past `len(candidate.Tasks)`
     falls back safely to the last phase without leaving `Phases` empty.
   - Keep `implement.Inspect` strict for new starts (no `--resume` / `--run`).
2. **Resume screen and stage label (`internal/cli`, `internal/tui`)**:
   - `chooseResume` calls `implement.InspectResume` instead of `implement.Inspect`.
   - Add `Stage string` to `tui.ResumeInfo` (`"final gate"` when
     `run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved`, `"integration"` when
     `run.Group != nil && run.Group.Integrating`, empty otherwise).
   - When `ResumeInfo.Stage != ""`, `roleForm` (`internal/tui/form.go`) displays the stage instead of a misleading
     `phase N task M` (for example, `run <id> · final gate · round <R>`) and, when `Stage == "final gate"` and
     `f.final != nil`, defaults the initial assignment scope to `scopeFinal` so the person immediately sees and can edit
     the final gate's worker, reviewers, and round budget.
   - Update `printRunPlan` (`--print` with `--resume` / `--run`) to print the active post-task stage when
     `run.Gate != nil` or `run.Group != nil`.

### `--max-rounds` on resume

```mermaid
sequenceDiagram
  participant User
  participant CLI as cli.implementCmd
  participant Plan as orchestrate.LoadResumePlan
  participant Runner as orchestrate.runner

  User->>CLI: implement <slug> --run <id> --max-rounds 4
  CLI->>CLI: validate maxRounds >= 1 (allow with --resume/--run)
  CLI->>Plan: LoadResumePlan(..., maxRounds)
  Plan->>Plan: apply MaxRounds to Roles, Roster, Final
  CLI->>Runner: Start(Plan)
  Runner->>Runner: applyRunRoles adopts planRoles.MaxRounds
  Runner->>Runner: finalGate checks gate.Round > Final.MaxRounds
```

1. **CLI flag rules (`internal/cli/implement.go`)**:
   - Remove `f.maxRoundsSet` from `implementFlags.impliesNewRun()`, while keeping `f.maxRoundsSet` in
     `impliesOrchestrated()`.
   - Validate `if flags.maxRoundsSet && flags.maxRounds < 1 { return errors.New("--max-rounds must be at least 1") }`.
   - Pass `maxRounds` (`flags.maxRounds` when `flags.maxRoundsSet`, else `0`) to `orchestrate.LoadResumePlan`. Update
     the `impliesNewRun()` error message so it no longer mentions `--max-rounds`.
2. **Resume plan and runner (`internal/orchestrate`)**:
   - Add `MaxRounds int` (zero when unset) to `ResumeInput`, `LoadResumePlan`, and `PlanResume`.
   - In `PlanResume`, when `in.MaxRounds > 0`:
     - Set `plan.Roles.MaxRounds = in.MaxRounds`.
     - If `plan.Final != nil`, set `plan.Final.MaxRounds = in.MaxRounds`.
   - In `runner.applyRunRoles` (`internal/orchestrate/run.go`), when `sameAgents(planRoles, saved)` is true and
     `planRoles.MaxRounds > 0 && planRoles.MaxRounds != saved.MaxRounds`, adopt `saved.MaxRounds = planRoles.MaxRounds`
     and persist `r.run.Roles = &saved` alongside the new `r.run.Final` from `resumeRun`.
   - Note: `setup` (`internal/orchestrate/run.go`) already resets `r.run.Round = 1`, `r.run.Gate.Round = 0`, and
     `r.run.Group.Round = 0` on resume, so the new `MaxRounds` applies cleanly to the fresh round budget in task, phase,
     integration, and final-gate loops.

### Rejected alternatives

- **Fixing only `--no-pick`**: Would leave interactive `implement <slug> --run <id>` broken.
- **Letting `implement.Inspect` always succeed when all tasks are done**: Would allow a brand-new `implement <slug>`
  (with no active run) to open the start screen on an already-finished change instead of pointing to `good-vibes done`.
- **Adding a separate `--final-max-rounds` flag**: Unnecessary complexity; when recovering a run stopped in the final
  gate, `--max-rounds` naturally raises the active budget for the resumed run.

## Verification

- `implement.InspectResume` returns a valid `Brief` with `Done == Total` when all tasks are `[x]`, while
  `implement.Inspect` still returns the `all tasks in ... are done` error.
- CLI and orchestrator tests covering a run stopped in `final-review` (`max rounds reached in the final gate`):
  - `implement <slug> --run <id>` opens the resume preview focused on the final gate without returning
    `all tasks are done`.
  - `implement <slug> --run <id> --print` prints the final gate stage and updated `max rounds`.
  - `implement <slug> --run <id> --max-rounds 4 --no-pick` resumes the final gate with `Final.MaxRounds == 4` and
    completes when reviewers approve on the new budget.
  - `implement <slug> --run <id> --max-rounds 0` fails validation with `--max-rounds must be at least 1`.
  - Resuming a task-stopped or group-integration-stopped run with `--max-rounds` adopts the new `Roles.MaxRounds` even
    when agents are unchanged.
- TUI tests for `roleForm` with `ResumeInfo.Stage == "final gate"` and `Done == Total`.
- Run `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint`.

## Risks

- **Breaking `LoadResumePlan` signature for existing callers/tests**: Many tests in `internal/orchestrate` and
  `internal/cli` call `LoadResumePlan(dir, cfg, slug, runID, teams)`. Adding a new helper `LoadResumePlanWithOptions`
  (or `ResumeOptions`) keeps existing call sites untouched or limits changes to one clear parameter struct.
- **Overwriting a custom `Final.MaxRounds` when `--max-rounds` is NOT passed**: Only override `plan.Roles.MaxRounds` and
  `plan.Final.MaxRounds` when `in.MaxRounds > 0` (i.e., `--max-rounds` was explicitly set).
- **Empty phase selection in TUI when `Brief.Phases` is empty**: `InspectResume` keeps all phases in `Brief.Phases` and
  `Brief.Focus` avoids emptying `Phases` when `phase > len(Phases)`, preventing out-of-bounds panics in `roleForm`.

## TODO

Effort: medium (coordinates CLI flag parsing, brief inspection, TUI resume preview state, and orchestrator round-budget
persistence across sequential, group, and final-gate resume paths)

### Phase 1: Resume preview and brief for post-task stops

- [x] Add `implement.InspectResume` and harden `Brief.Focus` for completed TODOs, keeping `implement.Inspect` strict for
      new runs, with unit tests in `internal/implement`.
- [x] Update `cli.chooseResume`, `cli.printRunPlan`, and `tui.ResumeInfo` / `tui.roleForm` so runs stopped in
      `final-review` or parallel-group integration open the resume preview cleanly on the active stage, with CLI and TUI
      tests.

### Phase 2: Allow `--max-rounds` on resume

- [x] Allow `--max-rounds` (>= 1) alongside `--resume` / `--run` in `internal/cli/implement.go`, update `PlanResume` and
      `runner.applyRunRoles` in `internal/orchestrate` to apply and persist the overridden `MaxRounds` on both `Roles`
      and `Final`, and verify with end-to-end resume tests.
- [ ] Docs: update `docs/reference/commands.md` and `docs/concepts/orchestrated-runs.md` to document resuming stopped
      final-gate/integration runs and using `--max-rounds` on `--resume` / `--run`.
