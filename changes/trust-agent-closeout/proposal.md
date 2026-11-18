---
slug: trust-agent-closeout
status: implementing
created: "2026-11-18"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-18T19:34:38Z"
amends:
    - glossary
    - readme
effort: medium
---

# Trust the agent's close-out

## Context

Closing a finished change stops for human sign-off on the close-out. Orchestrated runs already write the close-out
after the final gate approves, and the `gv-close` skill writes it for manual changes, yet both paths pause so a person
can read the prose, delete a draft marker, and approve before `good-vibes done` runs.

```mermaid
flowchart LR
  RUN[run or close skill] -->|writes draft marker| CO[close-out]
  CO -->|blocked by marker| HUMAN[person reviews and edits]
  HUMAN -->|removes marker| DONE[good-vibes done]
  DONE --> ADR[ADR]
```

Once a person accepts the proposal and the code passes verify and review gates, the close-out only distills working
papers into the ADR. Requiring manual approval on that summary turns closing a finished batch into another review chore
even when the person already trusts the agent to write it.

## Goals and non-goals

**Why now:** human attention belongs on deciding what to build and reviewing proposals, not approving agent-written
close-out summaries after every run has already passed its gates.

**Success looks like:**

- An agent-written close-out is ready for `good-vibes done` right away, with no draft marker and no human approval
  step.
- Orchestrated runs still write the close-out automatically after the final gate approves, and `gv-close` still writes
  it for changes without a run.
- Landing hints, CLI prompts, skills, and docs point straight from a written close-out to `good-vibes done`.
- `good-vibes done` still requires the close-out to exist and have all required sections (unless forced).

**Non-goals:**

- Removing the close-out step itself or stopping orchestrated runs from writing close-outs.
- Having `good-vibes done` invoke an agent automatically when a close-out is missing.
- Removing human acceptance from proposals.

## Decision

```mermaid
flowchart LR
  subgraph Before
    direction LR
    B1[agent writes close-out] -->|draft marker| B2[person reviews and clears marker]
    B2 --> B3[good-vibes done]
  end
  subgraph After
    direction LR
    A1[agent writes close-out]:::changed --> A2[good-vibes done]
  end
  classDef changed stroke-width:3px
```

Drop the human approval step and draft marker from the close-out flow so any valid agent-written close-out goes
straight into `good-vibes done`. Orchestrated runs write a finished close-out by default when enabled, `gv-close` closes
or hands off without waiting for human sign-off, and landing hints point straight to `good-vibes done`.

**Why this way:** removing the marker and gate across both orchestrated and manual flows eliminates the pause cleanly
while keeping section validation intact, which beats an opt-in config toggle that keeps two sets of prompts and rules
for a review step we want gone.

**Why `medium`:** the change spans several packages—close-out validation, run orchestration and prompts, CLI landing
hints, config defaults, skill templates, and docs—and needs careful alignment across boundaries such as how a run
handles an existing close-out once the draft marker no longer distinguishes human edits from run output.

**Why `amends`:** `glossary` needs an edit to remove or redefine the `Close-out draft` term, and `readme` needs an edit
to drop close-out review from the human responsibilities under Philosophy.
