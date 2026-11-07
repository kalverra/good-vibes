---
slug: reviewer-feedback
status: implementing
created: "2026-11-07"
accepted_by:
    - Adam
accepted_at: "2026-11-07T16:43:47Z"
effort: medium
---

# Replace blocker/nit verdicts with compact, actionable reviews

## Context

Reviewers are usually the strongest, most expensive models in a run. Today their prompts ask for bare one-line bullets
labeled `blocker` or `nit`. That shape fails in two ways:

1. **Paltry feedback.** A reviewer reads the design, diff, and worktree, then compresses its judgment into vague
   fragments with no priority order, no note of what the change got right, and often no concrete fix. The worker has to
   guess what the reviewer meant, spending extra rounds or missing the real design flaw.
2. **Ignored nits.** Only blockers send work back. Nits are copied into handoffs and the run summary, where no agent
   acts on them. Giving reviewers a `nit` escape hatch invites them to downgrade real design, naming, or test problems
   into notes nobody fixes. Since an agent is already in the loop, fixing a small issue costs far less than carrying it
   into the main branch.

```mermaid
flowchart LR
  R[Reviewer] -->|writes| V[Verdict]
  V -->|blocker: vague 1-liner| W[Worker retry]
  V -->|nit: optional note| H[Handoff & summary]
  H -.->|unfixed| M[Main branch]
```

## Goals and non-goals

**Why now:** default runs review once at the end with top-tier models. Spending those tokens on shallow `blocker` and
`nit` bullets wastes the best reasoning in the run and leaves known flaws in the final branch.

**Success looks like:**

- Every review uses a compact, structured format modeled on the PR review plan: a brief summary of intent, what is good,
  and ranked issues to fix with locations, violated principles, and concrete fixes.
- Output stays tight: no diff narration, no filler, and no restated rules, so expensive reviewer output tokens go only
  to high-signal judgment.
- The `blocker` vs `nit` split is gone. Every issue a reviewer raises requires a fix; if nothing needs changing, the
  verdict approves and omits the issues section.
- Task, phase, handoff, and final reviews share the same mental model, and the dashboard, run summary, and status views
  reflect unified findings instead of separate blocker and nit counts.

**Non-goals:**

- Adding severity tiers that workers can skip. If something is not worth fixing, the reviewer should not write it down.
- Asking reviewers to emit full replacement files or long code blocks when a short concrete fix suffices.
- Changing when reviews happen (`task`, `phase`, or `change` cadence) or how round budgets work.

## Decision

```mermaid
flowchart LR
  subgraph Before
    R1[Reviewer] --> V1[blocker / nit list]
    V1 -->|blockers only| W1[Worker]
    V1 -->|nits parked| S1[Handoff & summary]
  end
```

```mermaid
flowchart LR
  subgraph After
    R2[Reviewer] --> V2["Compact review: Intent, Good, Bad (new)"]
    V2 -->|all Bad items| W2["Worker fixes all (changed)"]
    V2 -->|strengths & status| S2["Dashboard & summary (changed)"]
  end
```

Replace the `blocker`/`nit` bullet list with a compact structured review across every reviewer prompt: **Intent** (one
or two sentences on what the change does), **Good** (short bullets on sound patterns worth keeping), and **Bad** (ranked
findings ordered by correctness, design, tests, performance, and naming, each naming the location and concrete fix).
Drop the `nit` category from prompts, verdict parsing, handoffs, run state, and the UI; any item under **Bad** sends the
work back to the worker to fix all of them in one round. Keep output token cost low by instructing reviewers to omit
**Bad** on approval, cap **Intent** and **Good** to a few lines, and never restate the diff.

This beats keeping `nit` with stricter prompting because any optional bucket still trains reviewers to hedge and leaves
known debt unfixed. Effort is `medium` because reshaping prompts and verdict parsing requires holding the orchestration
loop, run-state compatibility, and TUI rendering contracts in context together, though the control flow itself stays
linear.
