---
id: adr-usage-rollup
title: Use one usage value and one rollup for run spend
type: decision
summary: Add one usage value type to the orchestrator with a single way to add two values together, including the per-role split.
area: runs
closed: "2026-11-04"
---

# Use one usage value and one rollup for run spend

## Context

Every agent turn reports the same six numbers: active time, cost, whether cost is known, and input, output, and cached
tokens. The code holds those numbers in seven different shapes: the harness report, the orchestrator's task totals, run
totals, per-role totals, the fields copied onto each checkpoint, the status feed's usage block, and the TUI's task and
agent stats. At least eight loops add them up, in the orchestrator, the run summary, the status feed, the TUI, and the
Herdr panel.

The loops already disagree:

- Landing a parallel lane adds cost even when no turn reported a cost. The summary and the feed skip unknown cost.
- The status feed reports two run costs from two loops. One counts only saved checkpoints. The other also counts the
  turn in flight. During a live turn they differ.
- The run summary leaves out lanes that have not landed. The feed counts them.
- The rule "landed lanes are already folded into the run, so skip them" is written out four times.

Each new surface that shows spend copies another loop, and each copy is a chance to get the rules wrong.

## Goals and non-goals

**Goals:**

- One usage value that every part of the binary uses for spend.
- One rollup that totals usage for a run, a phase, a lane, or a role, and owns the in-flight and landed-lane rules.
- Every surface that shows spend for the same scope shows the same number.

**Success looks like:** the summary, `status --json`, the Herdr panel, and the TUI agree on run, phase, and role spend
during and after a parallel run, and table tests cover the in-flight, unknown-cost, and landed-lane cases directly.

**Non-goals:**

- Changing how harnesses report usage, or estimating spend for harnesses that report none.
- Changing what the panel or TUI shows. Only the numbers behind it change, and only where they were wrong.
- Keeping old `state.json` files readable. This repo is a PoC, so breaking changes are fine.

## Decision

Add one usage value type to the orchestrator with a single way to add two values together, including the per-role split.
Checkpoints, in-flight turns, run totals, and role totals all carry that value instead of copying its fields. Next to
it, add one rollup that takes a run record and a scope and returns its usage. The rollup holds the only copy of the
rules for unknown cost, in-flight turns, and lanes that have or have not landed.

The run summary, lane landing, the status feed, and the TUI call the rollup instead of keeping their own loops. The feed
sends the rolled-up numbers, so the panel stops summing in JavaScript.

This beats fixing each loop in place. Fixing in place keeps eight copies of the rules, and the next surface adds a
ninth. A shared helper that callers still feed field by field would also fall short, because the rules about which
checkpoints and lanes count would stay with each caller. This change is the base for `run-view`, which needs one trusted
source of spend.

## Consequences

Spend now has one shape and one set of rules. `orchestrate.Usage` holds active time, cost, whether cost is known, and
the three token counts for a checkpoint, an open window, a lane, or a role. `Run.Usage(scope)` is the only place that
decides which checkpoints and windows count for a run, phase, lane, or task. The summary, the status feed, the Herdr
panel, and the dashboard read that rollup instead of keeping their own loops.

Easier: a new surface that shows spend calls the rollup instead of copying eight summing rules. The surfaces now agree
during a live parallel run: the run's integration window counts, and the summary includes unlanded lanes. Landing no
longer invents cost when no harness reported one, so `has_cost` stays honest. A task's checkpoint and its open window
report duration the same way, both measured as wall-clock time.

Harder: old `state.json` files load with zero checkpoint usage, so a run started before this change shows `$—` and no
tokens. An in-flight window now grows between turns, including verify time, which means spend visibly ticks up while
nothing is running. A landed phase distributes no spend to its tasks; the phase line keeps the total. The panel's mod
must be reinstalled because the feed moved to version 2, and an old mod shows a version error until
`good-vibes herdr setup` runs.

Revisit: whether task scope should ever count an in-flight window for a live task, and whether the wall-clock window
should exclude verify time so the running number moves only during agent turns.

## Alternatives considered

- **Fix each summing loop in place.** Rejected: it keeps eight copies of the landed-lane, in-flight, and unknown-cost
  rules, and the next surface adds a ninth.
- **A shared `add` helper that callers feed field by field.** Rejected: the rules about which checkpoints and lanes
  count would stay with each caller, which is where they already disagree.
- **Keep `RoleUsage` as a separate type.** Rejected: it carries the same six numbers as a usage value. One type with one
  `Add` keeps role merging in one place, and a role entry is prevented from nesting another roles map.
- **Put the rollup in `internal/feed`.** Rejected: summary and landing live in `internal/orchestrate` and cannot import
  the feed. The rollup belongs next to the run record it reads.
- **Keep both run costs on the wire.** Rejected: `run.cost_usd` and `run.usage.cost_usd` came from two loops and
  disagreed during a live turn. The feed now sends one, and the version bump tells old clients to upgrade.

## Implementation notes

- The design described filling only `PlanTask.Usage`. Implementation also added `PlanPhase.Usage` from `PhaseScope`,
  because moving task spend off the last task would otherwise leave a landed phase with no total in the dashboard. The
  phase line now carries the rollup and the task lines carry their own checkpoints.
- Phase 3 runs as a parallel surface track, and its verify skipped lint and tests because those configs matched no
  changed files. The final gate ran the full suite on the merged tree, so the checks pass, but a parallel phase cannot
  rely on its own verify alone.
- During a parallel group, the run cursor's integration window counts under `run.Phase` while it is open, then its
  checkpoint lands under the phase being integrated. Phase numbers can differ for a few seconds; run totals stay right.
- `r.stop` snapshots only the run cursor. A stop during a parallel group leaves each lane window's duration stale until
  that lane next saves.
- The dashboard sums task stats for a phase and falls back to the phase rollup only when no task carries spend. A phase
  with task spend plus a review-fix or integration checkpoint will under-report until the run view replaces it. The
  design accepts this for now.
- Tests use `mise` to fetch `good-vibes` and `golangci-lint`. `go test ./...`, `golangci-lint run ./...`,
  `good-vibes check`, and `good-vibes docs lint` pass on the merged tree.

## Follow-ups

- Move phase folding and group usage from `internal/herdr/mod/panel.js` into the feed, then delete `groupUsage`. This is
  the part of `run-view` that removes the last JavaScript summing loop.
- Make the TUI dashboard read run and phase spend from the rollup instead of summing live task stats, so review-fix and
  integration checkpoints count. This is covered by `tui-run-view`.
- Snapshot every lane's in-flight window in `r.stop`, or record the stop-time lag on each lane as accepted, so a stopped
  parallel run does not report short durations until the next save.
- Add a table test that pins the concrete values `wireUsage` produces, rather than mirroring the converter with a test
  helper, so a wrong conversion fails the golden test.
- Collapse the repeated scalar-add logic in `Usage.Add`, `mergeRoleEntry`, and `Usage.Record` into one helper, drop the
  unreachable `Landed < 0` branch in `unlandedLanes`, and give `WindowTestHelper` a real writer so `r.report` can drop
  its `Stdout != nil` test guard.
