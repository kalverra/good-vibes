---
id: adr-land-ux
title: Guided landing screen and recovery at the end of a run
type: decision
summary: Replace the one-line landing prompt with a preflight check, an interactive landing screen, and in-place recovery for dirty trees and merge conflicts.
area: runs
closed: "2026-11-10"
---

# Guided landing screen and recovery at the end of a run

## Context

An orchestrated run starts and runs inside a full-screen TUI, then ends with a raw line prompt:
`Land <branch>? [m]erge / [c]heckout / [l]ater`. Both the interface and the git flow underneath it break down in normal
use:

1. **Abrupt, bare prompt.** After the dashboard closes and dumps the run summary to stdout, the user gets a one-line
   stdin prompt with no context on what the branch holds, what branch is currently checked out, or whether landing will
   succeed.
2. **Checkout and merge fail on routine dirty trees and exit.** A person often edits the change folder, accepts a
   proposal, or touches another file while a run is in flight. If any main-tree file differs from the run's start copy,
   merging prints an error and exits the CLI. Checking out the branch does not even move matching change-folder copies
   aside first, so untracked proposal or design files make checkout fail immediately.
3. **No recovery loop.** Replaying checkpoints removes the run worktree before attempting to merge or checkout. When git
   refuses the landing, the command exits non-zero, leaving the person to figure out git commands by hand or ask an
   agent to finish the merge.

```mermaid
flowchart LR
  Run[Finished run] --> Raw[Raw stdin prompt]
  Raw -->|merge or checkout| Replay[Remove worktree & replay branch]
  Replay --> Git[Git merge or checkout]
  Git -->|dirty tree or conflict| Exit[Error printed & CLI exits]
  Exit -.->|manual fix| Agent[Person asks agent to merge]
```

## Goals and non-goals

**Why now:** every finished run hits this step. A flow that exits on dirty files turns the last thirty seconds of an
autonomous run into manual git recovery.

**Success looks like:**

- When a run finishes on a terminal, a TUI landing screen shows the outcome, commit count, target branch, and preflight
  status of the main working tree before the user chooses an action.
- Clear options let the user merge into the current branch, keep or switch to the run's own branch, change commit
  grouping (`task`, `phase`, or `squash`), or leave the branch for later with exact commands shown.
- Both merge and branch-checkout handle the run's own change-folder files cleanly.
- When dirty files or conflicts block landing, the screen stays open, names the exact files and why they conflict,
  offers safe recovery actions (such as stashing local changes, overwriting stale change-folder copies, or switching to
  keeping the run on its own branch), and lets the user retry without exiting.
- The standalone `commit` command shares the same preflight checks and guided recovery so manual landing works just as
  smoothly.

**Non-goals:**

- Automatically discarding a user's uncommitted code edits without asking.
- Resolving three-way code merge conflicts without a user or agent; when histories diverge with real code conflicts, the
  flow guides the user or hands off cleanly rather than guessing.
- Pushing branches to a remote or opening pull requests.

## Decision

```mermaid
flowchart LR
  subgraph Before
    D1[Run finishes] --> P1[Line prompt: m / c / l]
    P1 --> L1[One-shot merge or checkout]
    L1 -->|unstaged changes| E1[Hard exit]
  end
```

```mermaid
flowchart LR
  subgraph After
    D2[Run finishes] --> I2["Preflight check (new)"]
    I2 --> T2["Interactive landing TUI (new)"]
    T2 -->|merge, checkout, or keep branch| A2[Apply landing]
    A2 -->|blocked by dirty tree| R2["Guided recovery & retry loop (new)"]
    R2 --> I2
  end
```

Replace the one-line prompt with an interactive TUI landing flow backed by a preflight check and recovery loop. Before
asking, the binary inspects the main checkout against the replayed run branch to see whether a fast-forward merge, a
merge commit, or a branch switch will succeed cleanly, or which files stand in the way. The TUI presents the run
outcome, the landing choices (merge into current branch, switch to the run branch, keep the run branch checked out or
ready on its own, or do nothing yet), and any preflight warnings. Both merge and checkout move matching change-folder
copies aside, and when modified or untracked files block the chosen action, the screen offers concrete resolutions
(stash local edits and apply, overwrite stale change files with the run's version, or keep the work on its own branch)
with step-by-step feedback until landing succeeds or the user exits on purpose.

This beats printing longer error messages on exit because the user can resolve dirty-tree issues in place with one
keystroke instead of dropping to a shell or another agent session. Effort is `medium` because safe git worktree/index
recovery and interactive TUI state transitions require careful reasoning about git edge cases across multiple packages,
without redesigning the core run loop.

## Consequences

Ending a run no longer drops a person into a bare line prompt or a fatal git error. A terminal now shows what the branch
holds, what the main checkout will do, and which files stand in the way, then lets the person merge, switch, keep the
branch, or regroup the commits without leaving the screen. Recovery is in place: stale change files and overlapping
edits are backed up or stashed only after a choice, and a blocked landing keeps the screen open instead of exiting.

Every done checkpoint run now replays before the person chooses, so keeping the branch for later still leaves real
commits on it and removes the worktree lock. Checkout backs up the change folder the same way merge already did, and
`good-vibes commit --merge|--checkout` shares the preflight and recovery.

The cost is more moving parts at the last step. Landing has a screen and a non-terminal executor, preflights more than
once per attempt, and compares different revision ranges for merge and checkout. Those ranges are the subtle part: a
switch replaces the whole tree, so it also blocks on files only the main checkout changed after the branch point. The
ready view warns about that case separately, and the docs now explain the difference.

We would revisit the duplicate preflight if it starts producing stale labels, and the line prompt if it keeps a second
landing path alive only for tests.

## Alternatives considered

**Print longer errors and exit.** Rejected. The failure is interactive: the person is at the terminal when landing
fails, and a message cannot show preflight state, cycle commit grouping, or accept an overwrite or stash choice without
scrolling.

**Auto-stash the main tree and pop it after landing.** Rejected. Silently touching uncommitted work can leave a
half-applied stash when the pop conflicts, especially when the person never expected landing to modify their files.

**Let the TUI call `gitx` directly.** Rejected. The screen stays a pure state machine with its own `LandPreflight` and
`LandProblem` types. `landSession` remains the only thing that runs git, which keeps the screen testable and lets
`commit` reuse the same executor.

**Offer re-check after a merge conflict.** Rejected. A conflicting merge already aborts and leaves the tree clean, so
there is nothing to fix and a retry would hit the same conflict. The recovery view offers switching to the branch
instead, and `r` only appears when a stale or conflicting file blocks the landing.

**Preflight configured `merge`/`checkout`, then open recovery before trying.** Rejected in favor of running the landing
first and opening the screen only when it returns a problem. The person sees the same `LandProblem`, and the executor's
decision is not duplicated in two places.

## Implementation notes

The design said the stash action would also cover stale change files when they were not backed up. The implementation
stops instead when a person declines the overwrite, so change-folder edits never get swept into a stash. The approach
section was updated in phase 1.

`backupMainTreeCopy` gained an `overwriteStale` argument and now runs `InspectLanding` itself rather than a separate
`LandBlockers` call. As a result a single landing attempt preflights more than once: once for the screen and again right
before touching files. That is deliberate for the action, but the displayed preflight can be slightly older than the one
the action uses.

The screen uses its own preflight and problem types so `internal/tui` never imports `gitx`; the CLI copies blocker paths
and the backup directory into them. The grouping toggle persists `run.CommitPer` and is disabled for real-commit runs,
whose signed commits must not be rewritten. In recovery, `p` is also disabled, because a replay would not clear a
working-tree blocker.

Merge and checkout compare different ranges. A merge uses `HEAD...<branch>`, so it leaves files only the main checkout
changed alone. A checkout uses `HEAD..<branch>` because it replaces the whole tree, so a file the main checkout changed
after the branch point blocks it too, and the ready view says so. The current behavior is in
`docs/concepts/orchestrated-runs.md` under "Landing when a run ends" and `docs/reference/commands.md` under "Landing
screen".

Limits a person will hit: a non-interactive landing refuses and names every blocking file; it never moves or stashes
work. A failed stash pop leaves the branch landed and the stash entry in `git stash list` for a manual pop. A run that
already wrote real commits skips the replay, and the grouping toggle stays off.

`applyLand` replays before it validates `implement.final.land`, so a bad config value still removes the run worktree and
writes the branch before returning the error. The work is committed, but the ordering is worth knowing.

## Follow-ups

- Pass the actual signed state from `good-vibes commit <slug> --merge --sign` into `landSession`, so `p` is not offered
  when the branch was replayed signed. `canCycle` currently reads only `cfg.Implement.Commit`.
- Derive the recovery option counts from `LandProblem.Files` instead of the earlier preflight, so a file edited in
  another shell between the ready view and `Apply` cannot produce labels such as `Overwrite 0 stale file(s)`.
- Validate `implement.final.land` before `applyLand` replays, so a config typo does not remove the worktree and write
  the branch before the error.
- Expand the keep-branch message (and `printLandCommand` for non-terminals) to mention `--checkout` and say the branch
  already holds the replayed commits.
- Delete the line-prompt `askLand` path and its test export, or comment why it stays. With the screen available on any
  terminal, production no longer reaches it.
- Compute one preflight per landing attempt and hand it to both the screen and the action, removing the duplicate
  `InspectLanding` call in `backupMainTreeCopy`.
