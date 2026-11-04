# Phase 1 handoff: Human agent names in the runner

## Done

- Added `Reviewers int` to `runner.Options`.
- Replaced `agentNameWith` and `rolePrefix` with:
  - `agentName(change, role string, reviewers int)`, which formats `<change>-<role>[-phase<n>]`.
  - `agentRole(base string, reviewers int)`, which drops the lane number from a single reviewer (`reviewer`) and keeps
    it when there are multiple (`reviewer-1`, `reviewer-2`). It also handles final gate roles (`final-worker`,
    `final-reviewer`, `final-reviewer-2`).
  - The phase suffix comes from the existing `roleBaseTeam` helper (`p2` becomes `-phase2`). No phase marker means no
    suffix.
- `agentName` falls back to `gv` when the change slug is empty.
- `WrapWith` now builds the agent name from `opts.Change`, the role, and `opts.Reviewers`. Its signature argument is
  reserved (`_ string`) and no longer changes the name.
- Updated `runner_test.go`:
  - Table test covers worker, single reviewer, multiple reviewers, final worker, final reviewer, numbered final
    reviewer, no phase, and the empty-change fallback.
  - Lane phase test covers phase suffixes and single vs multiple reviewer names.
  - Removed the old hash and signature tests.
- Updated `core_test.go`:
  - The test runner now sets `Reviewers: 2`.
  - Child terminal names use the human format (`rate-limit-api-worker`, `rate-limit-api-worker-phase3`,
    `rate-limit-api-reviewer-1-phase4`).
  - `gv.role` stays the unphased base role (`worker`, `reviewer-1`).

## Deviations

- The design says "replace `agentNameWith`". The function is gone rather than kept under the same name, because the new
  formatter needs the change slug and reviewer count instead of a run ID and signature.
- `WrapWith` still accepts a signature for the orchestrator call sites, but the parameter does not affect the name.
  Phase 2 can remove it once phase-scoped adapter resolution lands.

## Open issues

- Agent names no longer include the run ID. Two concurrent runs of the same change, role, and phase would collide. The
  design accepts this risk because `ensure` stops a stale agent before starting a new one.
- Changing a harness or model for the same change/role/phase no longer creates a new agent name. `ensure` reuses or
  stops the existing agent, and `checkAgent` rejects a different harness. Phase 2 should confirm this is the intended
  behavior when it re-resolves adapters at phase boundaries.

## Files touched

- `internal/runner/runner.go`
- `internal/runner/runner_test.go`
- `internal/runner/core_test.go`
- `changes/herdr-agent-names/design.md` (phase 1 task ticked)

## Next-phase notes

- Wire `Reviewers: len(roles.Reviewers)` into both `herdrrunner.New` calls in `internal/orchestrate/run.go` and
  `lane.go`.
- Add the `agentRole` phase qualification in `run.go` to match `lane.go`, and re-resolve sequential adapters in
  `startPhase` so names gain the new phase suffix.
- Phase 2 may drop the now-unused `WrapWith` signature parameter if it touches both call sites.
- Docs still need the naming update in `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md`.
