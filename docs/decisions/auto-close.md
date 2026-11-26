---
id: adr-auto-close
title: Close finished runs automatically before landing
type: decision
summary: Run the deterministic close step inside the run worktree right after close-out and summary generation, recording a dedicated `close` checkpoint before replay and landing.
touched:
    - ARCHITECTURE.md
    - internal/change
    - internal/cli
    - internal/config
    - internal/gitx
    - internal/orchestrate
related:
    - architecture
    - change-lifecycle
    - commands
    - config
    - getting-started
    - orchestrated-runs
area: runs
closed: "2026-11-20"
---

# Close finished runs automatically before landing

## Context

An orchestrated run already passes its final gate, writes a trusted close-out with no human sign-off required, writes
its run summary, and opens the landing screen where you pick a commit grouping and sign every commit. Yet the change
folder stays open on the branch.

After signing and landing, you still have to run `good-vibes done`, refresh the docs index, and stage, commit, and sign
those edits by hand. In a PR workflow this is worse: you must close the change and make an extra signed commit on the
feature branch before pushing, or the PR ships a stale change folder with no ADR.

```mermaid
flowchart LR
  FG[final gate approved] --> CO[write close-out + summary]
  CO --> LAND[landing screen: group + sign + land]
  LAND -.->|by hand| DONE[good-vibes done + docs index]
  DONE -.->|by hand| SIGN2[commit + sign again]
```

## Goals and non-goals

**Why now:** close-outs are already written and trusted automatically, and commit signing already lives on the landing
screen. Leaving `done` as a manual post-landing chore breaks the one-pass finish for both local merges and pull
requests.

**Success looks like:**

- After an approved run writes its close-out and run summary, it automatically closes the change inside the run
  worktree: writes the ADR (with touched areas, related docs, and `Docs checked`), refreshes the docs index, removes the
  change folder, and records a `close` checkpoint.
- Auto-close is on by default when close-out is enabled, and configurable so a project or person can turn it off and
  keep manual `good-vibes done`.
- Close failures are soft: if the close-out was not written or a close check refuses (such as an ADR id collision or a
  missing decision doc type), the run records the reason in its summary and status, leaves the change folder intact, and
  still finishes so manual `good-vibes done` works as today.
- Commit replay emits the `close` checkpoint as its own commit under task and phase groupings so earlier commits keep
  the proposal and design reachable in git history for `pr-body` permalinks, and signing on the landing screen signs the
  close commit together with every other commit in one pass.
- Landing an already-closed branch cleans up leftover run artifacts (worktree, lane branches, checkpoint refs) and
  reports the written ADR path instead of prompting the user to run `good-vibes done`.
- `good-vibes done` stays unchanged for interactive sessions, batch closes, and runs where auto-close is off or failed.

**Non-goals:**

- Keeping archived proposals, designs, or handoffs in the repository; the ADR stays the only permanent record on disk,
  with git history preserving pre-close working papers.
- Pushing branches or opening pull requests. That is `publish-prs`.
- Changing the ADR format or removing `good-vibes done`.
- Auto-closing stopped or unapproved runs.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[final gate approved] --> B2[close-out + summary]
    B2 --> B3[replay + land + sign]
    B3 -.->|by hand| B4[good-vibes done + commit]
  end
  subgraph After
    A1[final gate approved] --> A2[close-out + summary]
    A2 --> A3[auto-close checkpoint: ADR + index + remove folder]:::new
    A3 --> A4[replay + sign all + land or PR]:::new
  end
  classDef new stroke-width:3px
```

Run the deterministic close step inside the run worktree right after close-out and summary generation, recording a
dedicated `close` checkpoint before replay and landing. When close-out is off, fails, or any close check refuses, skip
auto-close softly and fall back to today's manual `good-vibes done` hint.

**Why this way.** Closing as the last checkpoint before replay means every commit—including the ADR, docs index update,
and folder removal—replays, signs, and lands in one pass whether you merge locally, check out the branch, or open a PR.
Offering close only on the landing screen adds extra TUI choreography and forces a second signing pass whenever someone
signs before closing; leaving close until after landing forces manual commits and breaks clean one-step PR publishing.

**Why `medium` complexity / `medium` risk.** The change spans run orchestration, close planning, docs indexing,
checkpoint replay, landing hints and cleanup, and run state persistence, requiring care around worktree-versus-main-tree
git invariants and soft-failure recovery without introducing concurrency or external network state.

**Why `amends`.** `architecture` needs an update because its overview diagram and lifecycle invariants currently place
closing (`done` and folder removal) only on the main checkout after landing, whereas orchestrated runs will now close
inside the run worktree before landing.

## Consequences

Approved orchestrated runs now finish in one pass: ADR generation, docs index refresh, and change-folder removal happen
inside the run worktree before replay, so local merges, checkouts, and PR branches land without a manual
`good-vibes done` or a second signing step. Moving ADR provenance helpers into the shared change package also eliminates
drift between `good-vibes done` and automated close.

On the other hand, status inspection, resume, and landing can no longer assume `changes/<slug>/` exists in the worktree
for a finished run. Run state (`Run.Close`) and `ChangeCopy` now bridge that gap across deletion and main-tree cleanup.
We would also revisit passing the repository base name explicitly to `docs.Tree.WriteIndex` if index generation later
derives the project name from config or git root instead of the working directory.

## Alternatives considered

- **Close inside the landing TUI on demand.** Rejected because it duplicates close orchestration across TUI, CLI, and
  non-interactive land paths and forces a second signing pass when commits are signed before closing.
- **Run `good-vibes done` on the main checkout after merge.** Rejected because it leaves unstaged edits on `main` that
  require a manual commit, and it fails PR workflows that need the ADR committed on the feature branch before pushing.
- **Fold close edits into the last task checkpoint.** Rejected because deleting `changes/<slug>/` in the last task
  commit erases `proposal.md` and `design.md` from every commit on the branch when the change was untracked on `main`,
  breaking `good-vibes pr-body` permalinks.

## Implementation notes

- `git read-tree --reset -u` does not remove untracked files created by `plan.Apply()` (such as a partial ADR), so
  auto-close rollback stages all worktree files before resetting to the pre-close tree.
- Resuming a run after auto-close previously failed when setup, loop, and completion tried to validate the deleted
  `changes/<slug>/` folder; those paths now bypass change-folder validation when `Run.Close` is already `closed`, and
  `status` retains `Done` auto-closed runs even though `changes/<slug>/` is gone from the worktree.
- Pre-feature runs and runs started with `implement.closeout.enabled` or `implement.closeout.auto_close` disabled keep
  `Run.Close` unset and never auto-close on resume.
- When close-out is missing or a close check refuses (such as an ADR ID collision or missing `decision` doc type),
  auto-close skips or rolls back softly so manual `good-vibes done` still works.
- Hand-edited files under `changes/<slug>/` on the main checkout still trigger `StaleChange` recovery during landing
  instead of being overwritten.

## Follow-ups

None.

## Docs checked

- docs/reference/commands.md — updated
