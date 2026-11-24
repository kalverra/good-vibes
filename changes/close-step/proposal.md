---
slug: close-step
status: implementing
created: "2026-11-23"
accepted_by:
    - adam
accepted_at: "2026-11-24T00:48:42Z"
depends_on:
    - run-branch-materialize
    - change-record
amends:
    - architecture
complexity: high
risk: medium
---

# Close a change through one module

## Context

A change closes in two places. A finished run auto-closes it inside the run worktree. A person runs `good-vibes done` on
the main checkout. Both end in the same `PlanDone` and `Apply`, but each caller builds the rest of the close by hand,
and the rest is most of it.

```mermaid
flowchart TD
  subgraph run[orchestrate: auto-close]
    RA[own doc id check] --> RB[provenance from worktree diff]
    RB --> RC[PlanDone + Apply]
    RC --> RD[refresh docs indexes]
    RD --> RE[close checkpoint + rollback]
    RE --> RF[Close.Status, ADR path]
  end
  subgraph cli[cli: good-vibes done]
    DA[run gate checks as closures] --> DB[own doc id check]
    DB --> DC[provenance from branch diff or handoffs]
    DC --> DD[PlanDone + Apply]
    DD --> DE[hand-kept forced-skips list]
  end
  subgraph readers[readers of the outcome]
    L1[land: isAutoClosed copy, closeHint]
    L2[status: isAutoClosed, CloseLine, CloseoutLine]
    L3[commit: closeADRPath fallback]
    L4[run: isAutoClosed, complete]
  end
  run --> readers
  cli --> readers
```

What drifts today:

- **Two close recipes.** The doc id clash check is written twice. Provenance comes from a worktree diff in one path and
  from the branch diff, then handoff `Files touched`, in the other. Auto-close refreshes an existing docs index; `done`
  does not, so `check` flags a stale index after a manual close.
- **Checks passed as closures.** `change` cannot import the run store, so the CLI hands `PlanDone` three closures. The
  one that honors `--force` hides that inside its body. The printed `forced: skipped ...` list is a string kept in sync
  by hand. The `Force` doc comment still mentions "a close-out nobody has reviewed", a check that no longer exists.
- **A six-argument provenance call.** `BuildDoneProvenance` takes two relative dirs, a slug, a scan, changed paths, and
  a change. Both callers assemble all six.
- **The ADR path in five spellings.** The run record, the close state, auto-close, `done`, and a commit fallback that
  hard-codes `docs/decisions/<slug>.md` each build it. The close commit body hard-codes `changes/`, and so does the
  post-landing hint, though the changes dir is configurable.
- **Two status machines read in many places.** `Closeout.Status` (pending, written, failed) and `Close.Status` (pending,
  closed, skipped, failed) are read by the run loop, land, status, the summary, and commit messages. `isAutoClosed`
  exists twice. The "what next after landing" answer lives in land.go and reads the folder by hand.
- **A wrong count on resume.** `complete` returns `finish(0, 0)` when the close already happened, so a run resumed after
  auto-close reports "done: 0/0 tasks" in its output and Done event. The real counts were read before the folder was
  deleted and never saved.

## Goals and non-goals

**Why now:** run-branch-materialize gives the close commit one replay op, and change-record gives the ADR path and
record one home. Once those land, closing is the last piece still split across `cli` and `orchestrate`. Every close
feature so far (auto-close, batch done, trusted close-out) had to touch both copies.

**Success looks like:**

- One close module answers "can this change close, and why not", "close it", and "what happened and what next". Run
  auto-close and `good-vibes done` both call it and run the same checks in the same order.
- Force is defined once. The module knows which checks `--force` skips, and the printed skip list comes from that, so it
  cannot drift.
- Run facts (unfinished run, final gate stage) reach the checks as data, not closures.
- Provenance is gathered inside the module from a slug and a place to read changes, not six arguments.
- Both paths refresh an existing docs index, so a manual close leaves `check` clean, as auto-close already does.
- The ADR path, the closed check, the status lines, and the post-landing next step each have one answer, read from the
  module. They honor the configured changes and decisions dirs.
- A resume after auto-close reports the real task counts. A failing test shows the bug first.
- Tests cover close through the module's interface; the CLI and run tests shrink to wiring.

**Non-goals:**

- Turning checkpoints into commits, signing, or `BranchHead`. That is run-branch-materialize; the close module calls its
  one op for the close commit.
- Rendering the ADR or reading a change's record. That is change-record; the close module uses its ADR path and
  renderer.
- Reading the effective run policy, such as whether auto-close is on. That is run-policy.
- The close-out agent turn itself: its prompt, repair turn, and worker choice stay in the run loop. Only the status it
  leaves moves.
- Changing the ADR format, `done` flags, landing modes, or run cleanup after close.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[orchestrate auto-close] --> B3[change: PlanDone, Apply]
    B2[cli done + closures] --> B3
    B1 -.-> B4[ADR path, statuses, next step: read in 6 places]
    B2 -.-> B4
  end
  subgraph After
    A1[orchestrate auto-close] --> CM[close module: check, close, outcome]:::new
    A2[cli done] --> CM
    CM --> A3[change-record: ADR path, render]
    CM --> A4[run-branch-materialize: close commit]
    A5[land, status, summary, commit] -->|outcome, next step| CM
  end
  classDef new stroke-width:3px
```

Add one close module below `cli`. It takes a change, the tree to close in, and the run facts it needs, and owns the
checks and force rules, provenance, the ADR write, the docs index refresh, the folder removal, rollback on a failed
worktree close, and both status machines' transitions. Callers read the outcome and the next step from it instead of
switching on status strings. The design places it so `orchestrate` and `cli` can both call it without an import cycle.

**Why this way.** Keeping the two paths and sharing more helpers is what we have now; each helper still leaves the
order, force rules, and outcome to the caller, and that is where the drift is. Moving `done` into the run loop would
make a manual close depend on a run that may not exist. One module with a small interface puts the rules in one place
and lets each caller stay a thin adapter.

**Why `high` complexity.** The worker must hold resume behavior, worktree rollback, two persisted status machines, and
two callers' invariants at once, and a refactor that only looks right can silently change which checks run under force.

**Why `medium` risk.** A mistake can delete a change folder early or leave a run unable to resume, but `done`, landing,
and auto-close already have broad CLI and run tests, and the folder stays in git history.

**Why `amends`.** `architecture` needs the code map to show closing as one module that both `orchestrate` and `cli`
call, since that moves a responsibility out of both.
