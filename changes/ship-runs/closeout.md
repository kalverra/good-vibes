# Close-out

## Overview

An approved run now leaves its branch by following a configured recipe, on a tree that was checked against the latest
base. The landing screen is still there, but it opens only for `ask` or when a step blocks.

```mermaid
flowchart LR
  subgraph Before
    B1[tasks on the base from start] --> B2[final gate on the old base]
    B2 --> B3[landing screen: press s, then m or o]
    B3 -->|conflict| B4[abort and fix by hand]
  end
  subgraph After
    A0[pre-checks: signing key, provider and base] --> A1[tasks]
    A1 -.->|forecast| A2[status, watch, feed, panel]
    A1 --> A3[sync to the base tip]
    A3 -->|conflict| A4[integration round: worker, verify]
    A3 -->|clean| A5[final gate on the tree that lands]
    A4 --> A5
    A5 --> A6{base moved again?}
    A6 -->|yes| A7[resync and verify]
    A7 --> A8
    A6 -->|no| A8[ship recipe: sign, then merge / checkout / pr]
    A8 --> A9[one report and summary]
  end
```

## Consequences

- Easier: one `implement.final.ship` list makes "sign, then PR" or "sign, then merge" a setting, not a sequence of
  keystrokes. A complete recipe ships with no key presses.
- Easier: the final verify and the final reviewer judge the tree that lands, because the run moves onto the base tip
  first. A base conflict gets the same integration round as a lane landing, so the resolution gets verify and review.
- Easier: base drift is visible before the gate. The forecast names the files a checkpoint would conflict in, and every
  view reads the saved value without running git.
- Easier: history stays linear. The recipe's merge is fast-forward only and refuses a wrong checked-out branch, so an
  unattended run cannot write a merge commit nobody asked for.
- Easier: the run ends with one report after `ship`, covering the sync, the commits and their signature state, and the
  result.

- Harder: a run can move its base, so resume gained the `sync` and `resync` stages, and every stage map in `runview`,
  `watch`, and the dashboard needs them.
- Harder: a conflicting sync rewrites checkpoint trees and folds the checkpoints that cannot rebase into one `sync`
  commit, so commit grouping can change after the run finished.
- Harder: `Run` carries `Sync`, `Forecast`, and `Ship`, each saved and resumed, and each one more thing to keep in step
  when a run stops mid-gate or mid-ship.
- Harder: a diverged base at ship time now blocks the unattended recipe and sends a person to the landing screen, where
  `MergeBranch` is still willing to write a merge commit.
- Harder: the change folder's `summary.md` is folded before ship, so only the run-folder copy carries the shipped
  result; the branch's copy keeps the planned recipe.

- Revisit: whether the forecast should read the remote base for a `pr` recipe instead of only the local tip.
- Revisit: whether parallel lanes deserve their own forecast instead of one run-level value.
- Revisit: whether resync verify should get a fix round rather than stopping on the first failure.
- Revisit: whether signature state should be read from the commits instead of the resolved recipe.

## Alternatives considered

- Merge the base into the branch. Rejected: one merge commit per run, and `land-batch` wants linear history.
- Rebase the branch with `git rebase` in the worktree. Rejected: checkpoints are trees on hidden refs, and a rebase
  stops mid-way in a state the resume plan cannot read. Tree merges are atomic and already proven by lane landings.
- Sync after every phase. Rejected: each sync can cost a worker turn; the forecast warns early, and one sync before the
  gate catches the drift that matters.
- Skip verify on a clean resync. Rejected: a clean textual merge can still break a build, and verify is cheap next to a
  broken `main`.
- Use `rerere` to avoid resolving the same hunk twice. Rejected: it records working-tree merges, while this flow merges
  trees; using the previous sync tip as the merge base gives the same property.
- Keep `MergeBranch`'s merge-commit fallback for the recipe. Rejected in the final fix: an unattended recipe must not
  rewrite history, so a diverged base or a wrong checkout becomes a `LandProblem` instead.
- Keep the single `land` action and signing as a screen key. Rejected: it is exactly the walk-away gap the change
  closes, and a recipe states the whole sequence once.

## Implementation notes

- The design promised a fast-forward merge step, but the first phase kept `MergeBranch`, which fast-forwards and
  otherwise merges. The final fix added `gitx.Repo.FastForward` and a `Run.BaseBranch` check, so the recipe now blocks
  instead of writing a commit or landing on whatever branch is checked out.
- A second base sync reused the `sync` checkpoint name and overwrote the first resolution's ref. The saved ref is now
  suffixed with the target's short commit, so both sync points stay inspectable.
- `Resync` runs final verify once, with no fix-round loop. A fix turn would leave an uncheckpointed tree that
  `Store.Materialize` refuses, and the design only named materialize. A failure stops the run resumable, and a resume
  reruns verify.
- `Resync` returns `(*Run, bool, error)` rather than the design's prose signature, because `ship` has to know whether
  the base moved to drive the single retry.
- The change-folder `summary.md` cannot hold the shipped result: it is folded into the last checkpoint before `ship`
  runs. `ship` rewrites the run-folder copy instead.
- `Run.Ship` is a saved field the design did not name. `BuildReport` and `BuildSummary` are pure, so the recipe's
  outcome has to live on the run; it also lets `status` read it later.
- An auto-closed run has no change folder in its worktree. Resync reads the design from the main tree and writes its
  notes to the worktree run folder, so the sync snapshot does not re-add the change folder.
- The merge pre-check only confirms the base branch exists, because the checkout can change during the run. The step
  itself compares the current branch before touching the tree.
- Limits a maintainer will hit: a resync verify command that writes files makes `Store.Materialize` refuse, so the run
  stops until a person discards or commits the edit. A partially blocked recipe records what ran but not why it
  stopped. Every resume of a stopped resync overwrites `verify-resync-a1.log`, because the single verify spends no
  gate attempt. A real-commit run whose config changed from `sign` to `unsigned` between start and ship reports
  unsigned, because the state comes from the recipe rather than the commits. `applyLandInteractive`, used by
  `commit --merge|--checkout`, is not recipe-aware and still allows a merge commit.

## Follow-ups

- Let resync verify spend a fix round, either by checkpointing before verify or by teaching `Store.Materialize` to
  accept a turn after the last checkpoint.
- Fetch the remote base for the forecast under a `pr` recipe, so remote-only drift warns before the gate instead of at
  the resync.
- Record each lane's forecast on its lane record, or mark the run-level value as shared, so parallel lanes do not show
  the last lane's files as if they were the whole run's.
- Save a stop reason on `Run.Ship` so a partially blocked recipe explains itself in the report and the summary, not
  only in the finishing command.
- Read signature state from the commits at ship time instead of from the resolved recipe.
- Run the design's end-to-end check in this repo: two changes to one file, land the first, ship the second with
  `["sign", "merge"]`, and confirm the forecast warned, the gate synced through an integration round, and `main` is
  linear and signed.
- Give each resync verify attempt its own log name, so a resumed run keeps the failed attempt next to the rerun.
