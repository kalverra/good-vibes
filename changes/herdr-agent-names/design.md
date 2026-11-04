# Design: Human agent names for Herdr runs

## Context

- **Runner naming today.** In `internal/runner/runner.go`, `agentNameWith` formats names as `gv-%s-%s`, combining a
  short role prefix (`w`, `r1`, `r2`) with a 6-character hex hash of the run ID and agent signature (e.g. `gv-w-f8e430`,
  `gv-r1-7a0b54`).
- **Options.** `runner.Options` already carries `Change` (the change slug), `RunID`, and `Worktree`. The runner uses
  `Change` for terminal labels (`gv.change`), but drops it from the agent name.
- **Herdr panel join key.** The desktop app mod (`internal/herdr/mod/panel.js`) joins live terminals to run roles via
  labels (`gv.run`, `gv.role`, `gv.team`), never by agent name. `gv.role` holds the base role (e.g. `worker`,
  `reviewer-1`), and `gv.team` holds the lane team (e.g. `p2`).
- **Phase roles in orchestrator.** `internal/orchestrate/lane.go` qualifies group lane roles with `-p<n>` (`worker-p2`,
  `reviewer-1-p2`). `internal/orchestrate/run.go` in single-lane mode passes unphased roles (`worker`, `reviewer-1`) and
  keeps the same adapters across phases when the lineup does not change.
- **Agent lifecycle.** In `internal/runner/core.go`, `hc run --name <name>` starts child terminals under the run
  terminal. When a session ends or starts fresh, `ensure` calls `stop`, which runs `hc kill <name>` and `hc rm <name>`
  before starting the new agent.

## Approach

### Agent name structure

Replace `gv-<prefix>-<hash>` with a readable name:

`<change>-<role>[-phase<n>]`

1. **Change prefix:** `opts.Change` (e.g. `change-dependencies`). If `opts.Change` is empty (such as in ad-hoc test
   runs), fall back to `"gv"`.
2. **Role:**
   - Worker $\rightarrow$ `worker`.
   - Single reviewer (`opts.Reviewers <= 1`) $\rightarrow$ `reviewer`.
   - Multiple reviewers (`opts.Reviewers > 1`) $\rightarrow$ `reviewer-1`, `reviewer-2`.
   - Final gate roles $\rightarrow$ `final-worker`, `final-reviewer` (or `final-reviewer-1`, `final-reviewer-2`).
3. **Phase suffix:**
   - Extracted from the lane role's team suffix via `roleBaseTeam` (e.g. `p2` becomes `phase2`).
   - If no team/phase marker is present (e.g. final gate), the phase suffix is omitted.

Examples:

- `change-dependencies-worker-phase1`
- `change-dependencies-reviewer-phase2`
- `change-dependencies-reviewer-1-phase2` (when 2+ reviewers exist)
- `change-dependencies-reviewer-2-phase2` (when 2+ reviewers exist)
- `change-dependencies-final-worker`
- `change-dependencies-final-reviewer`
- `gv-worker-phase1` (when change slug is empty)

### Preserving terminal labels

`coreHost.start` continues to label the child terminal with `gv.role=base` (e.g. `gv.role=reviewer-1`). This leaves
`internal/herdr/mod/panel.js` terminal matching and status feed joins untouched.

### Orchestrator phase and reviewer wiring

1. **Pass reviewer count:** `runner.Options` gains `Reviewers int`, populated by `lane.go` and `run.go` from
   `len(roles.Reviewers)`.
2. **Qualify single-lane roles:** `run.go` gains an `agentRole` helper matching `lane.go`, qualifying roles with `-p<n>`
   based on `r.run.Phase`.
3. **Re-resolve sequential adapters per phase:** `r.startPhase` re-resolves adapters for the new phase so worker and
   reviewer adapters receive the current phase's name.

## Verification

- **Unit tests for `agentName` (`internal/runner/runner_test.go`):**
  - Worker with change and phase: `change-worker-phase1`.
  - Single reviewer with change and phase: `change-reviewer-phase2`.
  - Multiple reviewers: `change-reviewer-1-phase2` and `change-reviewer-2-phase2`.
  - Final gate roles: `change-final-worker`, `change-final-reviewer`.
  - Empty change fallback: `gv-worker-phase1`.
- **Core runner tests (`internal/runner/core_test.go`):**
  - Verify `--name` passed to `hc run` uses the new human name.
  - Verify `--label gv.role` remains the base role (`worker`, `reviewer-1`).
- **Orchestrator tests (`internal/orchestrate/run_test.go`):**
  - Verify sequential runs advance agent names across phase boundaries.
  - Verify stop reasons report the human agent name when blocked.
- `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Risks

- **Terminal collision across runs:** If a previous run stopped abnormally leaving a named terminal in Herdr, `ensure`
  checks if the agent is kept (`a.keep(req)`). A fresh run does not keep the session, so `ensure` calls `stop`
  (`hc kill` and `hc rm`) before starting the new agent.
- **Label mismatch in panel:** Prevented by keeping `gv.role` set to the unphased base role (`worker`, `reviewer-1`),
  which matches `RunState.Roles`.

## TODO

### Phase 1: Human agent names in the runner

- [x] Add `Reviewers` to `runner.Options`, replace `agentNameWith` in `internal/runner/runner.go` with human-readable
      formatting (`<change>-<role>[-phase<n>]`), and update `runner_test.go` and `core_test.go` table tests for all role
      and reviewer cases.

### Phase 2: Phase-scoped orchestrator wiring and docs

- [x] Wire `Reviewers` and phase qualification (`agentRole`) into `internal/orchestrate/run.go`, `lane.go`, and
      `final.go`, re-resolving sequential adapters at phase boundaries, with orchestrator tests in `run_test.go`.
- [x] Docs: update the agent naming section in `docs/guides/herdr.md` and reference in
      `docs/concepts/orchestrated-runs.md`. Run `good-vibes docs lint`.
