---
slug: land-ux
status: implementing
created: "2026-11-07"
accepted_by:
    - Adam
accepted_at: "2026-11-07T16:43:47Z"
effort: medium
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
