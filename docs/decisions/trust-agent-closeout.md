---
id: adr-trust-agent-closeout
title: Trust the agent's close-out
type: decision
summary: Drop the human approval step and draft marker from the close-out flow so any valid agent-written close-out goes straight into `good-vibes done`.
area: changes
closed: "2026-11-18"
---

# Trust the agent's close-out

## Context

Closing a finished change stops for human sign-off on the close-out. Orchestrated runs already write the close-out after
the final gate approves, and the `gv-close` skill writes it for manual changes, yet both paths pause so a person can
read the prose, delete a draft marker, and approve before `good-vibes done` runs.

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

- An agent-written close-out is ready for `good-vibes done` right away, with no draft marker and no human approval step.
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

Drop the human approval step and draft marker from the close-out flow so any valid agent-written close-out goes straight
into `good-vibes done`. Orchestrated runs write a finished close-out by default when enabled, `gv-close` closes or hands
off without waiting for human sign-off, and landing hints point straight to `good-vibes done`.

**Why this way:** removing the marker and gate across both orchestrated and manual flows eliminates the pause cleanly
while keeping section validation intact, which beats an opt-in config toggle that keeps two sets of prompts and rules
for a review step we want gone.

**Why `medium`:** the change spans several packages—close-out validation, run orchestration and prompts, CLI landing
hints, config defaults, skill templates, and docs—and needs careful alignment across boundaries such as how a run
handles an existing close-out once the draft marker no longer distinguishes human edits from run output.

**Why `amends`:** `glossary` needs an edit to remove or redefine the `Close-out draft` term, and `readme` needs an edit
to drop close-out review from the human responsibilities under Philosophy.

## Consequences

- **Easier:** Closing a change no longer pauses for human review of `closeout.md` or manual deletion of a `draft: true`
  marker. Both orchestrated runs and `gv-close` produce a close-out ready for `good-vibes done`, and `good-vibes land`
  points straight to `good-vibes done <slug>`. Run state and config naming (`implement.closeout.enabled`,
  `CloseoutWritten`) now match what the step actually does.
- **Harder:** Without a pre-`done` human gate, weak close-out prose goes straight into `docs/decisions/<slug>.md`.
  Section validation, the orchestrator's repair turn, and editing the generated ADR afterward mitigate this. Removing
  `implement.closeout.draft` without an alias also breaks any existing config that set `draft = false`.
- **Revisit:** Because there is no longer a marker distinguishing human edits from run output, a fresh run (`!resuming`)
  skips the close-out turn whenever `closeout.md` already exists. If re-runs ever need to regenerate a prior run's
  close-out automatically, we will need a way to tell them apart.

## Alternatives considered

- **Opt-in config toggle for the draft gate:** Rejected because keeping two sets of prompts, landing hints, and
  validation paths for a review step we want gone adds complexity with no lasting benefit.
- **Keeping `implement.closeout.draft` as a config key or alias:** Rejected because a key named `draft` is misleading
  once close-outs are final, and breaking the config key aligns with the repo's PoC policy.
- **Unconditionally overwriting `closeout.md` on a fresh run:** Rejected because a person may have written or edited
  `closeout.md` beforehand; keeping any pre-existing file when `!resuming` preserves that work while `gv-close` remains
  available to update it.

## Implementation notes

- **Cross-package removal order:** The design placed removal of `CloseoutIsDraft` in Phase 1 before its caller in
  `internal/orchestrate` was updated in Phase 2. Removing it first would have broken compilation and failed Phase 1
  verification, so `CloseoutIsDraft` and `closeoutDraftProblem` stayed in place until `internal/orchestrate` was
  updated, then were removed in the final pass.
- **Legacy `draft: true` files:** `good-vibes done` still accepts older `closeout.md` files that carry `draft: true`
  front matter, validates the four required sections, and strips the marker when writing the ADR.
- **Config migration:** Existing configs that set `implement.closeout.draft` must switch to
  `implement.closeout.enabled`.

## Follow-ups

None.

## Docs checked

- docs/guides/agent-access.md — still true: the diff only drops draft and sign-off wording from the embedded `agents.md`
  block and the `close` skill. The doc describes `guide`, the stubs, and install/remove, and never mentions drafts or a
  review gate. It treats those templates as printed text, so the new wording flows through unchanged.
  (claude@claude-sonnet-5-5)
