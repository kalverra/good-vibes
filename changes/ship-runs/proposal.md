---
slug: ship-runs
status: implementing
created: "2026-11-25"
accepted_by:
    - adam
accepted_at: "2026-11-25T16:31:32Z"
amends:
    - architecture
    - glossary
complexity: high
risk: high
---

# Ship a finished run in one step, synced with its base

## Context

When a run passes its final gate, the person almost always does the same thing: sign the commits, then open a PR to the
default branch, or on a personal project merge straight into `main`. If the merge conflicts, they open another agent
session and ask it to clean up.

Each of those steps is manual today:

- `implement.final.land` takes one action: `ask`, `merge`, `checkout`, `pr`, or `none`. It cannot say "sign, then open a
  PR". Signing is the `s` key on the landing screen, so a person who wants signed commits must be there to press it.
- Nothing checks at start that the end will work. A missing signing key, a logged-out `gh`, or a missing remote shows
  up only after the run, when the person has walked away.
- The run branch is cut from `main` when the run starts and never looks at `main` again. Other runs land in the
  meantime. The final verify and the final reviewer judge code on an old base, so the tree that lands is one nobody
  checked.
- A merge that conflicts aborts and offers to switch branches. The fix happens outside the run, in an ad hoc agent
  session with no verify gate, no reviewer, and no record.

The run loop already knows how to fix conflicts. When parallel lanes collide, an **integration** round gives the
conflicted tree to the worker, then runs verify and review. Base drift gets none of that.

```mermaid
flowchart LR
  START[run starts<br/>branch from main] --> WORK[phases]
  MAIN[main moves on<br/>other runs land] -.->|never seen| WORK
  WORK --> FG[final gate<br/>on the old base]
  FG --> LS[landing screen]
  LS -->|press s| SIGN[sign]
  SIGN -->|press m or o| LAND[merge or PR]
  LAND -->|conflict| ABORT[abort]
  ABORT -.->|by hand| AGENT[ad hoc agent<br/>no verify, no review]
```

## Goals and non-goals

**Why now:** this runs at the end of every change, and it is where a walk-away run stops being walk-away. Batches make
it worse: the more runs land, the further each later branch drifts from `main`.

**Success looks like:**

- A project sets a **ship recipe** once: for example sign then PR, or sign then merge. An approved run follows it with
  no keystrokes when nothing needs a person. The landing screen remains for `ask` and for anything that blocks.
- Every need of the recipe is checked before the first task: a usable signing key, `gh` auth and a remote for a PR, and
  the base branch. A failure names the fix, like any pre-check.
- The run syncs with the latest base before its final gate, so final verify and the final reviewer judge the tree that
  will land.
- A conflict from that sync goes to an integration round inside the run: the worker resolves it, verify runs, and the
  final reviewer sees the resolution. No ad hoc agent.
- If the base moves again between the final gate and shipping, the run syncs once more. A clean sync ships. A
  conflicting one gets one more integration round and verify before it ships.
- `status`, `watch`, and the Herdr panel warn early when the run's branch will conflict with its base, naming the files.
- History stays linear: the run's commits sit on top of the latest base, with no merge commit unless a person asks.
- The run ends with one summary: verdict, checks, cost, time, commits and their signature state, and the merged hash or
  PR link.

**Non-goals:**

- Landing a batch of runs in order, or serializing landings in the main checkout. That is `land-batch`.
- Stacked branches and stacked PRs. That is `stacked-runs` and the existing PR flow.
- Choosing agents at start. That is `run-pairs`.
- Resolving conflicts with no verify gate, or merging when verify fails after a sync.
- Pushing straight to a protected branch. A recipe that merges into `main` stays local unless it says to push.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[phases on old base] --> B2[final gate]
    B2 --> B3[landing screen]
    B3 -->|s, then m or o| B4[land]
    B4 -->|conflict| B5[abort, ad hoc agent]
  end
  subgraph After
    A0[pre-check recipe needs]:::new --> A1[phases]
    A1 -.->|"conflict forecast"| AV[status, watch, panel]:::new
    A1 --> AS[sync with latest base]:::new
    AS -->|conflict| AI[integration round<br/>worker, verify]:::new
    AS -->|clean| A2
    AI --> A2[final gate<br/>on the tree that lands]
    A2 --> AR[ship recipe<br/>sign, then PR or merge]:::new
    AR -->|base moved again| AS2[re-sync, verify]:::new
    AS2 --> AR
    AR --> AD[one summary]:::new
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

Move base sync inside the run and run it through the machinery the run already trusts. Before the final gate, the
binary brings the run's work onto the latest base. A conflict becomes an integration round, the same one parallel lanes
use, so the fix gets verify and the final reviewer. Git does the cheap parts in code: a conflict forecast against the
base without touching any tree, conflict markers that show the common ancestor so the worker sees both sides' intent,
and recorded resolutions so a resolved hunk is not fixed twice.

The ship recipe replaces the single `land` action with an ordered list of steps, so "sign, then PR" is one setting.
Signing moves to the end of the recipe, after grouping is settled, as it is on the landing screen today. The recipe's
needs become pre-checks, so the run fails at start, not after an hour.

This beats asking an agent to fix conflicts after landing because that fix has no gate, no reviewer, and no record, and
it lands a tree no one tested. It beats merging the base into the branch because a merge commit per run clutters history
that `land-batch` aims to keep linear. It beats syncing at every phase because each sync can cost a worker turn, and one
sync before the final gate catches drift where it matters.

`complexity: high` fits because the work holds git and worktree state across replay, signing, sync, and resume, and a
surface fix here can hide a lost commit or a stale tree. `risk: high` fits because it rewrites branch history, touches
the main checkout and the remote, and git edge cases such as a moving base, signing, or a crash mid-sync are only partly
covered by tests.

The architecture's git and worktree safety section gains the base sync and the ship recipe. The glossary's
**Integration** term widens to cover base sync conflicts, not only lane landings.
