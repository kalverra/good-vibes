---
slug: review-gate-checks
status: implementing
created: "2026-11-16"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-16T17:20:46Z"
effort: medium
amends:
    - architecture
---

# Lock passing reviews into binary checks

## Context

Today, the binary tracks TODO task completion with checkboxes in `design.md` and tracks run approval in `state.json`. Those two signals can drift apart, and the binary's closing and check commands do not enforce that required reviews passed:

- A run that stops in the final gate with open issues still has every TODO task checked off, so `implement` inspection thinks the change is ready for `good-vibes done`.
- `good-vibes commit` only prints a warning when the final gate has not approved a run.
- `good-vibes check` and `good-vibes done` check TODO boxes and close-out sections, not whether each configured reviewer approved the work.

If a run stops with unaddressed review feedback—or if review state is bypassed—nothing in the binary's core checks locks the change from being treated as ready to close.

```mermaid
flowchart LR
  TASKS[all TODO tasks checked] --> CHECK[check and implement inspect]
  GATE[final gate stopped<br/>reviewers requested changes] -.->|not checked by| CHECK
  CHECK --> READY[reports all tasks done]
```

## Goals and non-goals

**Why now:** a failed review in the final gate leaves a change looking complete in `design.md` while the code still has open reviewer issues. Passing reviews need the same binary enforcement as task checkboxes.

**Success looks like:**

- Each required reviewer's pass is recorded and checked by the binary—such as binary-owned review checkboxes or approval state—so unapproved reviews are visible in the change and run state.
- `good-vibes check` and `good-vibes done` refuse (unless `--force` is passed on `done`) when required reviews have not passed, naming which review or reviewer is still open.
- A run that ended without reviewer approval cannot be reported as ready to close.
- Single-session or `--no-reviewers` workflows where no review is configured continue to work according to config.

**Non-goals:**

- Letting agents tick review or task checkboxes themselves; the binary remains the only writer of record ticks.
- Changing how reviewers format their verdicts or how fix rounds work.
- Fixing interactive resume of a stopped final gate (covered by `resume-final-gate`).

## Decision

```mermaid
flowchart LR
  subgraph Before
    BR[reviewer approves] --> BS[saved in run state only]
    BD[done and check] --> BT[check TODO tasks only]
  end
  subgraph After
    AR[each reviewer approves] --> AT[binary records review pass]:::new
    AD[done and check] --> AC[verify tasks and required reviews passed]:::new
  end
  classDef new stroke-width:3px
```

Lock passing reviews into the binary's own checks alongside task completion. When reviewers are configured for a run or final gate, each reviewer must record an approval (for example, binary-ticked review checkboxes or structured approval state verified by `check` and `done`) before the change counts as complete. `good-vibes done` refuses to close an unapproved change without `--force`, and `good-vibes check` reports missing or failed reviews clearly.

**Why this way.** Tying review approval into `check` and `done`—rather than relying only on `implement` or a warning in `commit`—ensures no downstream step can treat an unapproved change as done. Keeping the binary as the sole writer of review ticks preserves the invariant that agents cannot self-approve their own work.

**Why `medium`.** The change touches the change/design model or run-store validation, `check`, `done`, and the orchestrator's review recording, while preserving compatibility for `--no-reviewers` configs and `--force` closes.
