---
id: adr-close-step
title: Close a change through one module
type: decision
summary: Add one close module below `cli` that owns the checks, ADR write, and both status machines.
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - internal/change
    - internal/cli
    - internal/closing
    - internal/orchestrate
related:
    - architecture
    - change-lifecycle
    - commands
    - glossary
    - orchestrated-runs
area: changes
closed: "2026-11-24"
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

## Overview

Closing a change used to be assembled twice. `internal/closing` now owns the recipe, and both auto-close and
`good-vibes done` are thin adapters over it.

```mermaid
flowchart TD
  subgraph Before
    B1[orchestrate auto-close] --> B3[change: PlanDone + Apply]
    B2[cli done + check closures] --> B3
    B1 --> B5[own doc id check, provenance, index refresh, rollback]
    B2 --> B6[own doc id check, provenance, hand-kept forced list]
    B4[readers: land, status, summary, commit] --> B7[two isAutoClosed copies, five ADR path spellings]
  end
  subgraph After
    A1[orchestrate auto-close] --> CM[closing: check table, force rules, provenance, ADR, index refresh, rollback, close state]:::new
    A2[cli done] --> CM
    CM --> A3[change: PlanDone with skip set]
    CM --> A4[docs: scan, index refresh]
    A5[readers: land, status, summary, commit, run loop] -->|State.Closed, Line, NextStep| CM
  end
  classDef new stroke-width:3px
```

## Consequences

- **Easier:** one close path. A new close check or force rule is one table entry, and the `forced:` line prints from
  that same table, so it cannot drift from the skips.
- **Easier:** `good-vibes done` refreshes an existing docs index, so `check` no longer reports a stale index after a
  manual close.
- **Easier:** a run resumed after auto-close reports the real `n/n tasks` instead of `0/0`, because the counts are saved
  on the close state before the change folder is deleted.
- **Easier:** the ADR path, closed check, status lines, and post-landing next step each have one answer, and `NextStep`
  reads the configured changes dir rather than hard-coding `changes/`.
- **Harder:** `closing` now carries the worktree dependency. `Apply` snapshots the pre-close tree, writes the ADR,
  refreshes indexes, removes the folder, and calls the record callback; a maintainer changing that order has to keep the
  rollback in step.
- **Harder:** auto-close must pass `RunFacts` with the diff base set. A nil `Run` skips the run checks but also drops
  the diff-based `touched` list, so the ADR quietly falls back to handoff files.
- **Revisit:** a manual `done` still has no rollback. An index write failure there leaves the new ADR and the old change
  folder in place, because only a run worktree can be reset.

## Alternatives considered

- **Keep the two paths and share more helpers.** That is the state this change replaced. Every helper still left the
  order, the force rules, and the outcome with the caller, which is exactly where the two recipes drifted.
- **Put the close module in `orchestrate`.** It would avoid a new package, but a manual close of a change that never ran
  would route through the run-loop package and sit among the run files instead of standing alone and testable.
- **Pass checks as closures.** `change` cannot import the run store or the docs scan, so closures were the old answer.
  They hid the force rule inside a closure body and left the printed skip list to hand-keeping.
- **Give `Record` Snapshot and Materialize methods.** One callback does the run-loop work and keeps `Run` out of
  `closing`.
- **Have `Apply` return an undo function.** Rollback inside `Apply` means no caller can forget it, and run-only rollback
  code cannot drift from the shared write order.
- **Move `good-vibes done` into the run loop.** A manual close would then depend on a run that may not exist.

## Implementation notes

- The plan assumed the close commit body had one spelling once `CloseCommitBody` existed, but the squash message still
  rebuilt the bullet by hand and hard-coded `changes/`. It now reads the close checkpoint's `CommitBody`, so the squash
  bullet and the per-task close commit share one source. That second spelling was the plan's real miss.
- Two planned deletions did not happen. `cli`'s `relSlash` stays because `docs_cmds.go` still uses it, and
  `change.BuildDoneProvenance` stays exported because `closing.Prepare` is its caller.
- `change.PlanDone` now takes a skip set and tags each problem with its check name. A missing close-out is forceable; an
  incomplete one is not, even with `--force`.
- `Prepare` checks and renders the ADR for every slug before any `Apply`, so a batch that fails partway has plans
  prepared that were never written.
- A failed `Record` trims the in-memory checkpoint slice but leaves `refs/good-vibes/<slug>/close` at the rolled-back
  tree. It is stale bookkeeping only, since the next close overwrites it and `done` deletes the refs.
- The rollback test creates a loose-ref lock file to fail `update-ref`, so it assumes the files ref backend.
- An old `state.json` written before this change has no counts and still reports `0/0` once on resume.

## Follow-ups

- **Roll back a failed manual close.** Give `done` a pre-close snapshot of the main checkout (or write the docs index
  after the folder removal) so a failed index write leaves neither a half-written ADR nor a deleted folder.
- **Clear the stale close snapshot ref on a failed `Record`.** Delete `refs/good-vibes/<slug>/close` when the record
  fails, so rollback leaves no ref pointing at the discarded tree.
- **Port the rollback test off the files ref backend.** Drive the failure through an injectable hook so the test also
  runs on reftable.
- **Fold the two task-count reads.** `complete` still reads counts through `taskCounts` on the normal path and passes
  the saved copy only on the already-closed shortcut; one read would do.
- **Share the final-gate stage constant.** `closing` mirrors `orchestrate.GateStageApproved` as a local string because
  the import runs one way. Move the value to a package both can import so a rename cannot silently stop the gate check.

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: auto-close still refreshes existing indexes, deletes the change
  folder, snapshots and materializes a `close` checkpoint, resets on failure, and never repeats a settled close. Landing
  still prints `closed: <ADRPath>` or the `done`/close-skill hint, and the summary's Close-out and Close lines are
  unchanged. (claude@claude-opus-5-5)
