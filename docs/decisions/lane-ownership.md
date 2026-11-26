---
id: adr-lane-ownership
title: Let every lane own its tree, roles, and adapters
type: decision
summary: The run builds every lane with its own worktree, roles, and adapters.
area: orchestration
closed: "2026-11-05"
---

# Let every lane own its tree, roles, and adapters

## Context

The orchestrator runs each phase through a lane. A lane in a parallel group has its own worktree, roles, harness
adapters, and saved state. The plain sequential lane has none of its own. It borrows them from the run. So most lane
methods first ask "am I a group lane?" and fall back to the run's fields when not. The lane code asks that 16 times. The
run keeps copies of the worktree, worker, reviewers, and turn budget mainly so the sequential lane can borrow them.

Anyone changing lane behavior has to follow both paths, and a fix that only touches one path breaks the other.

The orchestrator tests have a related problem. The fake harness works out which turn it is serving by matching prompt
text, such as review or phase-finish headings. It makes 26 of these checks, even though each request already says which
role it is for. Editing a prompt template can break tests that have nothing to do with prompts.

## Goals and non-goals

**Goals:**

- Every lane, sequential or grouped, holds its own worktree, roles, and adapters, set when the lane is built.
- The only difference left between the two kinds of lane is where the lane saves its progress.
- The test fake picks its reply by request role, not by prompt text.

**Success looks like:** the lane code no longer branches on group membership outside saving progress, and editing a
prompt heading breaks only prompt tests.

**Non-goals:**

- Changing run behavior, prompts, scheduling, or landing. The `parallel-phases` decision still holds: a phase runs the
  same steps and prompts with or without a group.
- Changing the `state.json` layout.

## Decision

The run builds every lane with its own worktree, roles, and adapters. A sequential lane gets the run's values, and a
group lane gets its own. Lane methods read their own fields and stop falling back to the run. Saving progress stays the
one place that differs: a sequential lane writes to the run record and a group lane writes to its lane record. The run
drops the fields it kept only for borrowing.

In the same change, the test fake matches on the request's role and phase instead of on prompt text, so the tests follow
the contract the harness seam already has.

This beats a lane interface with two implementations. The two lanes share almost all their behavior and differ only in
where they save, so two implementations would copy the shared steps. One lane type with a small difference in saving
keeps the shared behavior in one place.

## Consequences

Every lane now owns its worktree, change store, lineup, adapters, Herdr runner, progress store, and scope. The run lane
is a normal lane too, so lane methods read their own fields instead of falling back to runner fields. `runner.roles`,
`runner.worker`, `runner.reviewers`, `runner.turns`, and `runner.changes` are gone.

The only branch left between lane kinds is where progress is saved. `runProgress` writes the run record; `groupProgress`
writes one `Run.Group.Lanes` entry. Every other step is shared.

`useRoles` is the single lineup writer. It owns the same-agents guard, keeps adapters across an unchanged phase, and
clears worker and reviewer sessions when the agents change. A resume seeds the run lane with `savedRoles()` so
`useRoles` can compare against the lineup that owns the saved sessions. A group lane seeds its constructor lineup for
the same reason.

The fake harness now dispatches on `harness.Request.Role` and `Step`, so editing a prompt heading only breaks prompt
tests. Real adapters ignore `Step`; it exists for callers and tests.

`state.json` keeps its layout. Group lane report labels come from `scope.tag`, and the Herdr runner line keeps its phase
prefix. The run lane's output is unchanged.

Easier: a lane behavior change lands once for both lane kinds. A new harness step is named by its caller instead of
inferred from prompt text. A lineup change and its adapter rebuild cannot drift apart.

Harder: setup order matters because `r.lane()` is only valid after `setup` builds it, and the run lane must be seeded
with the right lineup before the first `useRoles`. `groupProgress` assumes `Run.Group` is set for the life of a group
lane. `resolveRoles` clears sessions on any real agent change, so a caller that seeds the wrong lineup loses valid
conversations.

We would revisit the remaining name asymmetry around `agentRole`, and the real-harness parallel verification that was
deferred.

## Alternatives considered

- **A lane interface with sequential and group implementations.** Rejected because the two kinds share almost every step
  and would copy tasks, reviews, handoffs, verification, and resume handling. One lane type with a progress seam keeps
  the shared behavior in one place.
- **Keep a small prompt marker in the fake harness.** Rejected because it still couples every orchestrated test to
  prompt wording, which is the problem the `Step` field removes.
- **Extend `Role` with a step suffix such as `worker:handoff`.** Rejected because `Role` keys Herdr panes and saved
  sessions. Changing its values changes resume behavior.
- **Keep a save function plus cursor pointer instead of a progress seam.** Rejected because base, branch, head, status,
  and commits follow the same store. Separate pieces would spread the store choice across the lane.
- **Keep the `resolved` flag and the manual resume clear.** Rejected because the flag only existed to hide the wrong
  seeded lineup. Seeding `savedRoles()` lets `useRoles` own the comparison with no duplicate state.
- **Build adapters in `landGroup` before the phase moves.** Rejected because the adapters and report lines were built
  under the old phase, then rebuilt under the new one, and the run lane cleared sessions that the old landing did not.

## Implementation notes

- The design's prompt-heading verification changed: no test asserts the `# Finish phase` heading. Swapping the
  integration heading instead shows the intended result, where only `prompt_templates_test.go` fails.
- `StepFinalFix` and `StepFinalReview` carry phase 0 because neither belongs to a phase. `StepIntegrate` carries the
  group's last phase, matching the integration prompt.
- `useFinalRoles` stays separate from `useRoles` so the final gate keeps `final-worker` and `final-reviewer`. `useRoles`
  rebuilds when the agents or the naming key change; skipping on agents alone would name a new phase's adapters for the
  old phase.
- `lane.refreshPlan` does not exist in the current code, so phase 4 had nothing to route.
- `agentRole` still joins the current phase for both lane kinds rather than `scope.tag`. The run lane's Herdr names are
  `worker-p<phase>` today, and dropping the suffix would rename every run-lane agent and lose saved sessions.
  `scope.tag` drives feedback names, checkpoint refs, and report labels.
- The review pass fixed the stop path to always call `r.stop` and attach a lane-save failure, deferred the landing
  adapter rebuild until after the phase moved, restored the unchanged-lineup guard in `useLastGroupLineup`, removed
  `resolved` and the manual resume clear, seeded group lanes with their lineup, documented the `groupProgress` and
  `r.lane()`/`r.maxRounds()` invariants, moved report labels onto `scope.tag`, restored the group runner prefix, and
  removed the dead branch fallback and the `LaneStatus` alias.
- The real-harness `implement.teams = 2` comparison from the design was not run. The tagged e2e test and the full suite
  pass with the fake.
- `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Follow-ups

- Run the design's real-harness end-to-end check with `implement.teams = 2`, then compare `state.json`, lane branches,
  checkpoint refs, and Herdr pane names against a run on `main`.
- Carry the report prefix in `laneScope` instead of deriving it by trimming `p` from `scope.tag`, so a future tag format
  cannot silently change report text.
- If the run lane ever drops the phase suffix from its Herdr agent names, move `agentRole` onto `scope.tag` like the
  other lane names.
