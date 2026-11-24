# Close-out

## Overview

One `orchestrate` operation now turns a run's checkpoints into branch commits. The run loop, `commit`, `sign`, the
landing screen, and the landing replay all call it, so the branch and the run record agree after every replay. A replay
of a stopped run now records the new branch tip, so the first worker turn after a resume no longer rewinds the branch and
drops the commits the person asked for.

```mermaid
flowchart TD
  subgraph callers
    LOOP[run loop: task, group landing,<br/>final gate, summary, auto-close]
    CLI[commit / sign]
    SCREEN[landing screen: sign, regroup]
    LAND[landing replay, pr]
  end
  subgraph orchestrate
    CORE[Materialize<br/>grouping, signing, plans, replay,<br/>CommitPer, BranchHead]
    STORE[Store.Materialize<br/>worktree guard, core, save]
  end
  LOOP -->|under runner.mu, saves later| CORE
  CLI --> STORE
  SCREEN --> STORE
  LAND --> STORE
  STORE --> CORE
  CORE --> BRANCH[(run branch + run record<br/>agree on the tip)]
```

The core sets `CommitPer` and `BranchHead` only after `Replay` succeeds. `Store.Materialize` removes the worktree when
asked, calls the core, and saves; the run loop calls the core alone so its save stays under `runner.mu` and auto-close
can still roll back. The worktree safety rule moved out of `cli` with the replay, so "never replay over edits the run
did not checkpoint" lives in one place.

## Consequences

- **Easier:** adding a replay caller. `close-step` and `land-batch` call the operation instead of copying plans, the
  guard, the replay, and the field updates for a sixth time.
- **Easier:** reasoning about a resume. Every replay path writes `BranchHead`, so the head a resumed run resets to is
  always the commit the binary last wrote.
- **Easier:** changing how a replay works. Grouping fallback, plan building, signing, and the field ordering are one
  function, tested at module, store, and runner level.
- **Harder:** callers must choose `RemoveWorktree` correctly. The operation cannot infer it: `commit` keeps a stopped
  run's worktree, landing removes its own, and the wrong choice either deletes a worktree a resume needs or leaves one
  that locks the branch.
- **Harder:** the run loop must call the core, not `Store.Materialize`. A future edit that "simplifies" it to the store
  method saves outside `runner.mu` and races the check updates.
- **Revisit:** whether `RemoveWorktree` belongs in options at all, or should be a separate precondition a caller
  satisfies before calling.
- **Revisit:** group lanes still leave commits to landing. That is unchanged here, but it is now the only replay-adjacent
  path that does not go through the operation.
- **Revisit:** the worktree guard must remove the worktree before the replay, because the branch is checked out there. A
  replay that then fails leaves the worktree gone while the run record keeps naming it.

## Alternatives considered

- **Set `BranchHead` in each CLI copy.** The smallest patch for the live bug, but it leaves four copies free to drift
  again, and the next replay path would inherit the same gap. Rejected in favor of one operation.
- **Let `restoreBranch` accept any head the checkpoints could produce.** This tolerates a replayed head without fixing
  the record, but it weakens the guard that stops a worker from committing on its own. Rejected.
- **One entry point that always saves.** Simplifies the surface, but the run loop saves under its own lock and rolls
  back auto-close before saving. A saving core would double-save or persist a state the loop is about to undo.
  Rejected; hence the non-saving core plus the store method.
- **Leave the worktree guard in `cli` and pass a flag into the operation.** The replay would still know nothing about
  the rule that protects its own input, and every new caller would re-implement the check. Rejected.

## Implementation notes

- The design listed five operations and did not account for landing still needing the guard in Phase 1. It landed
  temporarily as the exported `orchestrate.RemoveWorktreeForReplay`, called from `land.go`, and Phase 2 unexported it
  once landing used `Store.Materialize`. The module's surface now matches the design.
- `MaterializeOptions.RemoveWorktree` is silently ignored by the core. A caller that reaches for `Materialize` with it
  set gets an in-place replay over a live worktree rather than an error. Only `Store.Materialize` honors it.
- If the replay fails after `Store.Materialize` removed the worktree, the saved run is untouched but `Run.Worktree` names
  a directory that no longer exists. The record is consistent with git; the worktree is not restored.
- `Store.Materialize` takes a `*gitx.Repo`, not a `Replayer`, because the guard calls `RemoveWorktree`. Callers that only
  have a `Replayer` can use the core, but then they own the save.
- `docs/concepts/orchestrated-runs.md` sits at its 1220-line budget. Edits there need a cut first; `good-vibes docs lint`
  passes today.
- The regression tests are `TestCommittedReplaySurvivesResume` and
  `TestReplayedGroupingSurvivesResumeForRealCommits` in `internal/orchestrate/materialize_resume_test.go`, plus
  `TestRunnerMaterializeReplayErrorLeavesRunAlone` for the failed-replay case.

## Follow-ups

- **`land-batch`:** add an `Onto` field to `MaterializeOptions` so a run can be replayed onto a new base, and call
  `Store.Materialize` from batch landing. The field was deliberately left out here.
- **`close-step`:** call `Materialize` from inside the run loop for the close commit, rather than giving close-out its own
  replay.
- **Guard misuse:** make the core reject or drop `RemoveWorktree` explicitly, or remove the field from the core's view
  entirely, so a caller cannot silently expect the store method's behavior.
- **Worktree restore:** decide whether a replay failure after worktree removal should restore the worktree or clear
  `Run.Worktree` so a resume visibly recreates it.
- **Group lanes:** if group lanes should write commits as they land instead of deferring to landing, route that through
  `Materialize` and retire the `groupProgress.commit` no-op.
