# Phase 2 handoff: Phase-scoped orchestrator wiring and docs

## Done

- `internal/runner` gained `Runner.SetReviewers`, so a lineup change after the runner starts still numbers reviewer
  agents correctly.
- Sequential adapters are phase-qualified:
  - `runner.agentRole` appends `-p<phase>` from `r.run.Phase`.
  - `resolveAdapters` wraps worker and reviewers with those names.
  - `startPhase` re-resolves adapters after `beginPhase`, so a phase boundary updates names even when the lineup does
    not change.
- Both `herdrrunner.New` call sites now pass `Reviewers: len(roles.Reviewers)` and refresh it through `SetReviewers` on
  every resolve.
- The final gate uses its own namer: `finalAgentRole` produces `final-worker`, `final-reviewer`, and numbered final
  reviewers with no phase suffix. `useFinalLineup` calls `resolveFinalAdapters`.
- Group completion now resolves sequential adapters after `beginPhase(next)`, fixing the phase name for the phase after
  a parallel group.
- Tests:
  - `run_internal_test.go` covers phase-qualified role names, `finalAgentRole`, and the roles passed through adapter
    resolution.
  - `run_test.go` now uses human agent names in blocked fake results and checks that worker and reviewer stop reasons
    name those agents.
- Docs updated:
  - `docs/guides/herdr.md` naming section, labels paragraph, and agent-finding examples.
  - `docs/concepts/orchestrated-runs.md` runner labels paragraph and the lane agent-name reference.

## Deviations

- The design asked for orchestrator tests in `run_test.go`. The phase-name helper and adapter-resolution tests are in
  `run_internal_test.go`, because they exercise unexported methods. `run_test.go` covers the stop-reason path with human
  agent names.
- `group.go` was touched as well. A group's next sequential phase is also a phase boundary, and without that change the
  adapters would keep the group phase's names.
- Added `Runner.SetReviewers`, which the design did not name. `Runner.Options` is fixed at construction, so a later
  lineup change otherwise leaves the reviewer count stale.

## Open issues

- Integration rounds after a parallel group still resolve through the sequential phase namer, whose phase is the group's
  first phase. If an integration worker's name could collide with that lane's agent name, a step-scoped integration name
  (for example `integration-worker`) may be worth adding later.
- Agent names no longer carry the run ID, so concurrent runs of the same change, role, and phase share a name. The
  design accepts this and relies on `ensure` stopping a stale agent.
- `good-vibes check` reports four pre-existing stale-doc warnings outside this change.

## Files touched

- `internal/runner/runner.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/run_test.go`
- `docs/guides/herdr.md`
- `docs/concepts/orchestrated-runs.md`
- `changes/herdr-agent-names/design.md` (phase 2 tasks ticked)

## Next-phase notes

This is the last phase. The change is ready for the close-out. Do not run `good-vibes done` until a person reviews the
close-out.
