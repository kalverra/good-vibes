---
id: adr-ship-runs
title: Ship a finished run in one step, synced with its base
type: decision
summary: Move base sync inside the run and run it through the machinery the run already trusts.
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - internal/analyze
    - internal/cli
    - internal/config
    - internal/docs
    - internal/feed
    - internal/feed/testdata
    - internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change
    - internal/gitx
    - internal/herdr
    - internal/herdr/mod
    - internal/implement
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/orchestrate/testdata/round_trace
    - internal/runview
    - internal/runview/testdata/project/.good-vibes/runs/20261104-120000-parallel-change
    - internal/tui
    - internal/watch
related:
    - analyze-reviews
    - architecture
    - commands
    - config
    - doc-front-matter
    - glossary
    - herdr
    - implement-sessions
    - living-docs
    - orchestrated-runs
    - run-state
area: runs
closed: "2026-11-25"
---

# Ship a finished run in one step, synced with its base

## Context

When a run passes its final gate, the person almost always does the same thing: sign the commits, then open a PR to the
default branch, or on a personal project merge straight into `main`. If the merge conflicts, they open another agent
session and ask it to clean up.

Each of those steps is manual today:

- `implement.final.land` takes one action: `ask`, `merge`, `checkout`, `pr`, or `none`. It cannot say "sign, then open a
  PR". Signing is the `s` key on the landing screen, so a person who wants signed commits must be there to press it.
- Nothing checks at start that the end will work. A missing signing key, a logged-out `gh`, or a missing remote shows up
  only after the run, when the person has walked away.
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

Move base sync inside the run and run it through the machinery the run already trusts. Before the final gate, the binary
brings the run's work onto the latest base. A conflict becomes an integration round, the same one parallel lanes use, so
the fix gets verify and the final reviewer. Git does the cheap parts in code: a conflict forecast against the base
without touching any tree, conflict markers that show the common ancestor so the worker sees both sides' intent, and
recorded resolutions so a resolved hunk is not fixed twice.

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
  stops until a person discards or commits the edit. A partially blocked recipe records what ran but not why it stopped.
  Every resume of a stopped resync overwrites `verify-resync-a1.log`, because the single verify spends no gate attempt.
  A real-commit run whose config changed from `sign` to `unsigned` between start and ship reports unsigned, because the
  state comes from the recipe rather than the commits. `applyLandInteractive`, used by `commit --merge|--checkout`, is
  not recipe-aware and still allows a merge commit.

## Follow-ups

- Let resync verify spend a fix round, either by checkpointing before verify or by teaching `Store.Materialize` to
  accept a turn after the last checkpoint.
- Fetch the remote base for the forecast under a `pr` recipe, so remote-only drift warns before the gate instead of at
  the resync.
- Record each lane's forecast on its lane record, or mark the run-level value as shared, so parallel lanes do not show
  the last lane's files as if they were the whole run's.
- Save a stop reason on `Run.Ship` so a partially blocked recipe explains itself in the report and the summary, not only
  in the finishing command.
- Read signature state from the commits at ship time instead of from the resolved recipe.
- Run the design's end-to-end check in this repo: two changes to one file, land the first, ship the second with
  `["sign", "merge"]`, and confirm the forecast warned, the gate synced through an integration round, and `main` is
  linear and signed.
- Give each resync verify attempt its own log name, so a resumed run keeps the failed attempt next to the rerun.

## Docs checked

- docs/concepts/implement-sessions.md — still true: its Pre-checks section covers the configured `implement.pre_checks`
  commands of a plain implement session. Only orchestrated `Start` adds the new `Builtin` recipe checks, and
  orchestrated-runs.md and config.md document them. (claude@claude-opus-5-5)
- docs/concepts/living-docs.md — still true: the diff only renames the vocab test fixture key from `final.land` to
  `final.ship`, and the doc names neither key nor any behavior that changed. (claude@claude-opus-5-5)
- docs/guides/analyze-reviews.md — still true: the `finding_test.go` edit is a `strings.SplitSeq` tidying with no
  behavior change to analyze. (claude@claude-opus-5-5)
- docs/reference/doc-front-matter.md — still true: the names test fixture change does not touch front matter fields, doc
  types, or lint rules. (claude@claude-opus-5-5)
