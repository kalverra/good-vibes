# Design: Include the phase handoff in the commit

## Context

`runner.endPhase` asks the worker for `handoffs/phase-<n>.md`, appends the run log and reviewer check, and
saves the run. The last task checkpoint was taken earlier, in `approve`, with `worktree.Snapshot`. Commit
replay uses the checkpoint trees, so the final phase's handoff, its run log, and any phase-end design edits
are absent from the branch.

Earlier phases already carry their handoff in the next task's checkpoint, because the file sits in the
worktree when that task is approved. Only the last phase is always affected, and any phase can be affected if
no task follows it.

## Approach

After the handoff and reviewer check are written, snapshot the worktree again under the phase's last task
ref (`refs/good-vibes/<slug>/task-<global>`) with the same message, and write the returned commit and tree
back into that checkpoint. `gitx.Worktree.Snapshot` already creates a commit from the current tree, so the
new snapshot has the handoff and the previous one is replaced.

The checkpoint stays where it is in the list. `CommitPlans` needs no change:

- `--per task` writes the final task commit with the handoff included;
- `--per phase` uses the last tree per phase, which now includes it;
- `--squash` uses the final tree.

The checkpoint time stays at approval. The handoff is part of that task's result, and restamping would make
replays differ for no benefit.

If a phase has no checkpoint (only possible if its tasks were already ticked), skip the re-snapshot.

## Risks

- The checkpoint ref is rewritten after the task was reviewed. Reviewers checked the task code, not the
  handoff; the handoff has its own reviewer pass.
- A crash between writing the handoff and re-snapshotting leaves the old tree. The worktree still has the
  files, and a resume repeats phase end. This is no worse than today.
- `run.Checkpoints` now points at a commit created after approval. Status and diff readers use it as the
  latest tree, which is what they want.

## TODO

### Phase 1: Re-snapshot at phase end

- [x] Re-snapshot the phase's last checkpoint after the handoff and reviewer notes
- [x] Test that the final checkpoint tree contains the last phase handoff
- [x] Docs: update docs/concepts/orchestrated-runs.md
