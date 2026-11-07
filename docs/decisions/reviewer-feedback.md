---
id: adr-reviewer-feedback
title: Replace blocker/nit verdicts with compact, actionable reviews
type: decision
summary: '```mermaid flowchart LR subgraph Before R1[Reviewer] --> V1[blocker / nit list] V1 -->|blockers only| W1[Worker] V1 -->|nits parked| S1[Handoff & summary] end ``` ```mermaid flowchart LR subgraph After R2[Reviewer] --> V2["Compact review: Intent, Good, Bad (new)"] V2 -->|all Bad items| W2["Worker fixes all (changed)"] V2 -->|strengths & status| S2["Dashboard & summary (changed)"] end ``` Replace the `blocker`/`nit` bullet list with a compact structured review across every reviewer prompt: **Intent** (one or two sentences on what the change does), **Good** (short bullets on sound patterns worth keeping), and **Bad** (ranked findings ordered by correctness, design, tests, performance, and naming, each naming the location and concrete fix).'
last_verified: "2026-11-07"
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

## Consequences

Reviewers now write one compact verdict for every cadence: `## Intent`, `## Good`, and, only when the verdict rejects,
`## Bad`. The `blocker` / `nit` split is gone from prompts, parsing, run state, handoffs, summaries, and every view. A
reviewer can no longer downgrade a real finding into a note nobody fixes; any item under `## Bad` sends the work back
and the worker fixes all of it in one round. Approvals stay short because the prompt tells reviewers to omit `## Bad`
and cap `Intent` and `Good`, so the most expensive models in a run spend output tokens on judgment instead of diff
narration.

Downstream, one number replaced two. The TUI, `watch`, the run summary, and the feed all report `issues`, and the feed
contract is now version `5`. That bump is the one sharp edge for users: an old Herdr mod rejects the new feed until
`good-vibes herdr setup` or an `implement` run with `herdr.app = "on"` refreshes it. Herdr pills show the verdict and
the issue count and open the verdict document for the full `Intent` / `Good` / `Bad`; the TUI inspector and `watch`
render the sections inline.

Old `state.json` files still load. `Cursor.Nits` and the `blockers` unmarshal shims are read-only carryovers, and no
current view reads them. They can go once enough old state files have aged out.

## Alternatives considered

- **Keep `nit` and tell workers to fix nits too.** Rejected. Two labels with identical behavior spend prompt and output
  tokens on classification arguments and still teach reviewers to hedge. One mandatory list is simpler to prompt and
  leaves less room to park debt.
- **Emit verdicts as JSON.** Rejected. Markdown with YAML front matter is easier for a person to read in
  `.good-vibes/runs/<id>/` and less brittle for agents to write than escaped multi-line JSON.
- **Add severity tiers the worker may skip.** Rejected as a non-goal. A tier a worker can skip recreates the nit escape
  hatch under a new name.
- **Show `Intent` and `Good` prose directly in the Herdr panel and board.** Rejected in favor of the existing pattern: a
  pill carries the verdict and count, and the review document pane holds the full text. Only the inline inspectors (TUI
  and `watch`) render every section.

## Implementation notes

- `ParseVerdict` is broader than the design described. Every bullet outside `## Intent` and `## Good` becomes an issue,
  not only bullets under `## Bad` or `## Findings`. This keeps custom reviewer templates working, ignores bare `None` /
  `n/a`, and still accepts legacy `blocker:` / `nit:` labels as issues.
- The two-tier fields were removed in two steps, not one. Phase 1 kept `Verdict.Blockers` / `Nits` and `Event.Blockers`
  / `Nits` so the read-only views still compiled; phase 2 migrated every reader and deleted them. `Cursor.Nits` and the
  `blockers` unmarshal shims remain deliberately.
- The design named `prompt_checks_test.go`, which does not exist. Prompt contract coverage lives in
  `prompt_templates_test.go` and `run_test.go`.
- The docs change reached past the two files the design named. `docs/concepts/change-lifecycle.md` and
  `docs/reference/commands.md` carried stale blocker/nit wording that the schema change made wrong.
- The feed version bump means the installed Herdr mod must be refreshed. That is expected behavior, not a regression.
- Tests and docs lint pass. The environment had no `go` or `golangci-lint` on `PATH`; tests ran with the mise-installed
  Go, and the binary ran the full lint check.

## Follow-ups

- Delete `Cursor.Nits` and the legacy `blockers` unmarshal shims in `GateState` and `GateVerdict` after old
  `.good-vibes/runs/*/state.json` files age out, and drop the `blockers` / `nits` keys from the `state_test.go` fixture.
- Add a standing legacy-fixture test that parses a `blocker:` / `nit:` verdict, so the compatibility fallback stays
  covered after the deprecated state fields go.
- If a stale custom `implement.prompts.reviewer` template still emits only `blocker:` / `nit:` bullets, rewrite it to
  the `Intent` / `Good` / `Bad` shape. Parsing keeps working, but such a template loses the compact-verdict benefits.
