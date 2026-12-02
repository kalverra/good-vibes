---
slug: trial-mode
status: designed
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
area: changes
complexity: medium
risk: medium
---

# Try good-vibes without committing anything

## Context

Without `init`, good-vibes adds no config, skills, or high-level docs. But the flow still writes into the tracked tree:
`propose` creates `changes/<slug>/`, and `done` writes `docs/decisions/<slug>.md`. A person who wants to try one change
on a shared repo must either commit those folders, which teammates see in review, or remember to delete them.

That makes a trial a team decision. The person cannot just try it on one change and decide later.

```mermaid
flowchart LR
  P[propose] -->|tracked| C[changes/slug]
  D[done] -->|tracked| ADR[docs/decisions/slug.md]
  C -.->|shows in git status and PRs| TEAM[teammates]
  ADR -.-> TEAM
```

## Goals and non-goals

**Why now:** "try it on one change" is the pitch for the team release, and today it leaves files behind.

**Success looks like:**

- One switch puts the whole flow in a private place git never tracks: proposals, designs, handoffs, run state, and the
  ADR.
- Code and doc edits the change makes still land in the repo as normal, so the trial produces a real PR.
- `status`, `check`, `implement`, orchestrated runs, and `done` all work the same in a trial.
- One command promotes a trial into the tracked layout when the person decides to keep good-vibes.
- `status` says clearly that the repo is in trial mode.

**Non-goals:**

- Sharing trial changes with teammates. A trial is one person's.
- Hiding the code changes themselves.

## Decision

```mermaid
flowchart LR
  subgraph After
    T[trial switch]:::new --> P[propose]
    P -->|untracked, private| C[trial folder: changes and ADRs]:::new
    IMPL[implement] -->|tracked as normal| CODE[code and docs]
    C -->|promote| TRACKED[changes/ and docs/decisions/]:::new
  end
  classDef new stroke-width:3px
```

Add a trial setting that moves the change folder and the decisions folder to a private location that git never tracks
and that `init` does not need to set up. Turn it on with one command and record it in a local, untracked config layer.
Add a promote command that moves trial changes and ADRs into the tracked layout.

**Why this way.** A private location needs no `.gitignore` edit, so the trial truly adds nothing to the repo. Pointing
`change.dir` at an ignored folder by hand already half works, but it leaves ADRs tracked and needs a `.gitignore` edit
the team sees.

**Why `medium` complexity.** Run worktrees must find the trial folder from a different checkout, and every reader of the
change and decisions folders must take the setting into account.

**Why `medium` risk.** It touches worktree paths and close, where a wrong path loses a change or an ADR. Tests that run
the full flow in trial mode and then promote it catch most of this.
