# Close-out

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
- **Easier:** the ADR path, closed check, status lines, and post-landing next step each have one answer, and
  `NextStep` reads the configured changes dir rather than hard-coding `changes/`.
- **Harder:** `closing` now carries the worktree dependency. `Apply` snapshots the pre-close tree, writes the ADR,
  refreshes indexes, removes the folder, and calls the record callback; a maintainer changing that order has to keep
  the rollback in step.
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
- **Have `Apply` return an undo function.** Rollback inside `Apply` means no caller can forget it, and run-only
  rollback code cannot drift from the shared write order.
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
