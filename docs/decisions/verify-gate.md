---
id: adr-verify-gate
title: Redesign the verify gate as a pre-review check
type: decision
summary: Treat the gate as a pre-commit check the binary owns and the worker can rehearse.
area: review
closed: "2026-11-04"
---

# Redesign the verify gate as a pre-review check

## Context

After every worker turn the binary runs `implement.verify`, a list of shell commands. The gate has two jobs. It makes
sure reviewers only see code that lints and passes tests. It also saves worker and reviewer tokens by running the same
checks once, the same way, instead of in every agent's turn. In practice it works against the worker in three ways.

1. **The worker is told not to check its own work.** The worker prompt has a hardcoded rule: "Do not run
   `go test ./...`, linters, or `good-vibes check`." The rule names Go commands whatever the project configures, and it
   applies to fix turns too. In the `change-dependencies` run, round 1 failed on one `nilerr` lint error. In round 2 the
   worker rewrote the line, could not run the linter, said the fix worked, and the same error came back. The run
   stopped. Re-running one linter on one package would have caught it in seconds.
2. **Verify failures spend review rounds.** A failed verify counts against `max_rounds`, the same budget meant to stop
   endless worker–reviewer arguments. With the default of 2, one bad fix of a mechanical lint error ends the run. The
   same thing happens in phase fix turns, group integration, and the final gate.
3. **The gate reports less than it could.** It stops at the first failing command, so a lint failure hides test failures
   until the next round. It sends the whole raw output. It never says when a failure is identical to the last one.
   Commands that could fix things deterministically, like formatters or `--fix` modes, are mixed in with the checks, so
   the gate quietly edits the worktree with no record of it.

The gate is valuable: 76 of the last 80 verify runs passed, and reviewers are told to trust its output instead of
re-running suites. But it costs the most where it should help most, on the fix turn after a failure.

## Goals and non-goals

**Goals:**

- The worker can run any configured check, scoped to what it touched, as often as it likes. After a verify failure it
  re-runs the failed check until it passes before it ends its turn.
- Worker and reviewer instructions about checks are built from config. No prompt names a specific command or tool the
  project did not configure.
- Verify failures have their own budget, separate from review rounds and higher by default. `max_rounds` counts only
  review rejections. A failure that comes back unchanged, after the worker said it fixed it, stops the run early, so a
  higher budget does not burn money on a stuck worker.
- One gate run reports every failing check, not just the first, with output trimmed to what the worker needs, and says
  when a failure repeats.
- Deterministic fixes, like formatters, run as their own step before checks, so the worker never spends a turn on them
  and the run log shows what the binary changed.
- The gate takes no longer than today, and less where it can: independent checks can run at the same time, and checks
  that no changed file affects can be skipped.
- Task turns, phase fix turns, group integration, and the final gate all use the same gate.

**Success looks like:** replaying the `change-dependencies` failure, the worker re-runs the linter on `internal/change`,
sees the error is still there, fixes it for real, and the gate passes on the next run without using a review round. A
worker prompt for a project whose only check is `npm test` mentions `npm test` and no Go tooling.

**Non-goals:**

- Replacing a project's own pre-commit hooks or CI. The gate runs commands; it does not manage tools.
- Caching results across runs or building a per-language test selector. Skipping checks is limited to what config
  declares.
- Changing how reviewers judge code. Reviewers still treat the gate's result as authoritative and do not re-run checks.
- Unlimited verify retries. The budget is larger, not gone.

## Decision

Treat the gate as a pre-commit check the binary owns and the worker can rehearse. Config describes checks, not just
command strings: each check has a name, its command, and optionally a narrower form the worker can run for fast feedback
and the paths it cares about. Fix commands are a separate list that the binary runs, and records, before any check. The
worker prompt is built from this config. It lists the checks and their fast forms, says the worker may run them while it
works, and asks it to re-run the failing ones on a fix turn. The worker gets fast feedback on its own terms, and the
binary still runs the full gate once, the same way, before any reviewer sees the code.

Verify gets its own failure budget, apart from review rounds. A failed gate sends a short fix turn with only the failing
checks' trimmed output and a note when the failure matches the last attempt, not the whole task prompt again. Several
identical failures in a row stop the run. A gate run executes every check, at the same time when they are independent,
so one round shows every problem. The task loop, phase fix turn, group integration, and final gate share this one gate,
so the budget and feedback rules work the same everywhere.

This beats raising `max_rounds`, which would also allow endless reviewer back-and-forth, and beats only deleting the "do
not run" rule, which leaves the worker guessing which commands match the gate. Removing the gate and letting the worker
verify itself would undo its two jobs: reviewers would see broken code, and every agent would pay to run the suite.
Keeping one binary-owned gate, with checks the worker can run itself, keeps both jobs and removes the guessing.

## Consequences

The gate now helps on the turn that matters. A failed check no longer spends a review round, so a mechanical fix can
take a few attempts without ending the run on `max_rounds`. The worker gets the configured commands, including a narrow
`quick` form, and a turn after a gate failure gets only the failing checks' tails plus a short note when the failure
repeats. The binary still runs the full gate before any reviewer sees the code, and it now runs independent checks at
the same time and skips checks whose `paths` match nothing in the diff.

The cost is a second budget to keep aligned. `Round` counts reviewer rejections and integration conflicts; `VerifyFails`
and `Repeats` count gate failures. Every loop (task, phase fix, integration, final gate) must call the right transition,
and a new loop that calls the wrong one silently mixes the budgets. Config is also a breaking change: the old
`verify = ["..."]` list fails to load, and the operator must write named checks. Log names changed from `r<round>` to
`a<attempt>`, so anything that globs old transcripts needs an update.

The most surprising behaviour is that a final gate whose only failures are verify failures is bounded by `max_fails` and
the repeat stop, not by `max_rounds`. A high `max_fails` can therefore buy many final fix turns. We would revisit that
bound and the per-group integration budget reset if either shows up as wasteful in real runs.

## Alternatives considered

- **Raise `max_rounds`.** Rejected because it also allows endless reviewer back-and-forth, which is the one thing the
  round limit exists to stop. Two budgets let the gate be generous without loosening the review argument limit.
- **Leave the gate alone and only delete the "do not run checks" rule.** Rejected because the worker would still have to
  guess which commands match the gate, and the mismatch between its checks and the binary's would remain.
- **Remove the binary-owned gate and let the worker verify itself.** Rejected because reviewers would see code that
  never passed a shared check, and every agent would pay to run the suite. The gate's two jobs are worth keeping.
- **Delegate to lefthook or pre-commit.** Rejected because not every project uses them, and the binary needs one shape
  that works everywhere. A project that already has hooks can still point a check at them.
- **Stop at the first failing check.** Rejected because a second hidden failure costs a whole worker turn. Running all
  checks, in parallel by default, keeps wall time near the slowest check.
- **Let the binary run `quick`.** Rejected because scoping needs per-language rules. The worker knows which package it
  touched; the binary owns the full run.
- **Keep the old string list as shorthand.** Rejected because the repo is a proof of concept and one config shape keeps
  validation, docs, and prompts simple.
- **Report the current failure streak in the handoff.** Rejected because a passing gate resets the streak, so the line
  would always read zero. A cumulative phase total was added instead of parsing logs for the same number.

## Implementation notes

- `Attempt` counts worker turns since the phase started, not since the current task. Log names carry the task, so
  per-phase numbering still keeps every transcript unique. `beginPhase` resets it; task advance resets only `Round`.
- The final gate's old `max_rounds` test was wrong for the new split. Verify-only failures now use `max_fails`, and
  `approveFinalGate` writes the `final` checkpoint when `Attempt > 1` (a fix turn ran) rather than when `Round > 0`.
- The design named four budget fields. The handoff line needed a failure count that survives a passing gate, so a fifth
  field, `VerifyTotal`, counts failures for the phase and is kept across a resume. The design was updated to match.
- A merge conflict spends an integration round when the problem is created, and a failed combined verify spends a gate
  attempt. A new problem starts a fresh team conversation at that point instead of using `Round == 0` as a sentinel, so
  a resumed integration keeps its saved sessions. Herdr resumes still clear sessions.
- Path skipping can hide a failure when a glob misses a dependency the check cares about. The final gate on the run base
  is the backstop, and the reviewer summary names skipped checks, but a project must list its dependencies in `paths`.
- The repeat stop depends on `Fingerprint`, which strips durations but not random ordering or timestamps. A tool that
  prints either will not repeat, so `max_fails` remains the backstop.
- The feed and watch report the task gate's `max_verify_fails` even while the final gate runs. The counter itself comes
  from the gate state, so only the displayed limit can be off when `final.verify.max_fails` differs.
- An old run record has no `attempt` or failure counters. Readers treat zero as unknown, and a resume gives the loop a
  fresh failure budget.

## Follow-ups

- Bound verify-only final-gate fix turns with a budget separate from `final.max_rounds`, or document that
  `final.verify.max_fails` is the only bound, and add a test for whichever rule wins.
- Make the feed and watch use the final gate's `max_fails` while the final gate is active, so `verify N/M` shows the
  limit that actually applies.
- Add a run-level test that replays the `change-dependencies` shape end to end and asserts the repeat note appears and
  the run stops on repeats rather than `max_rounds`.
- Add an integration review-blocker test that asserts the blocker spends a group round and leaves `VerifyFails` at zero.
- Revisit whether an approved integration problem should keep its cumulative verify count instead of resetting it, now
  that the handoff reports a phase total.
- Consider surfacing `VerifyTotal` in the status feed and panel if operators want phase-level failure counts outside the
  handoff.
