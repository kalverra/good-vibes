---
slug: usage-rollup
status: implementing
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T15:01:24Z"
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
