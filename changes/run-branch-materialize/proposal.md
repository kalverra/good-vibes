---
slug: run-branch-materialize
status: implementing
created: "2026-11-23"
accepted_by:
    - adam
accepted_at: "2026-11-24T00:48:42Z"
complexity: high
risk: high
---

# One operation writes a run's checkpoints to its branch

## Context

A run saves each approved task as a checkpoint. Something later turns those checkpoints into commits on the run branch.
Five places do that today, and each one repeats the same steps: pick a grouping, decide whether to sign, build the
commit plans, make sure the run worktree is safe, replay, update the run record, and save it.

- The run loop writes real commits after each task when `implement.commit` is `unsigned` or `sign`.
- `good-vibes commit` and `good-vibes sign` replay a stopped or finished run.
- The landing screen's sign and regroup keys replay a finished run.
- The landing replay, which `pr` also calls, replays a finished checkpoint run before it lands or publishes.

The copies disagree on which run fields a replay changes. The run loop sets both `BranchHead` and `CommitPer`. The other
four set only `CommitPer`. `BranchHead` is the commit the binary last wrote; after every worker turn the run resets the
branch to it, so a worker cannot commit on its own.

That gap is a bug. Run `good-vibes commit` or `good-vibes sign` on a stopped run whose worktree is still there. The
replay moves the branch, but `BranchHead` still names the old head, or is empty and falls back to the base. Resume the
run, and the first worker turn "restores" the branch to that old commit. The replayed commits, or the new signatures,
drop off the branch with a warning that blames the worker. The working tree keeps its files, so no code is lost, but the
history the person asked for is.

```mermaid
flowchart LR
  LOOP[run loop] --> R1[plans + replay<br/>sets CommitPer, BranchHead]
  COMMIT[commit / sign] --> R2[plans + worktree guard + replay<br/>sets CommitPer only]:::bad
  SCREEN[landing screen: sign, regroup] --> R3[plans + worktree guard + replay<br/>sets CommitPer only]:::bad
  LAND[landing replay, pr] --> R4[plans + worktree guard + replay<br/>sets CommitPer only]:::bad
  R1 & R2 & R3 & R4 --> BRANCH[run branch]
  classDef bad stroke-dasharray:4
```

## Goals and non-goals

**Why now:** the bug is live for anyone who commits or signs a stopped run and then resumes it. Two later changes
build here: `close-step` needs one answer for what the branch holds after close, and `land-batch` needs to replay a run
onto a new base. Both would add a sixth copy.

**Success looks like:**

- A failing test shows the bug first: commit a stopped run, resume it, and the replayed commits stay on the branch.
- One orchestration operation turns a run's checkpoints into commits on its branch. It owns grouping, signing, the
  worktree safety check, the replay, and every run field the replay changes, and it saves the run.
- The run loop, `commit`, `sign`, the landing screen, and the landing replay all call it. None of them builds plans,
  calls replay, or sets `CommitPer` or `BranchHead` itself.
- The operation is tested through its own interface, so the five callers need only thin tests.
- Output, command flags, and the history a replay writes stay the same.

**Non-goals:**

- New groupings, or new rules for when signing applies. `commit` without `--sign` still follows `implement.commit`.
- Changing commit message rules. Commit plans and their messages stay as they are.
- Close-out, auto-close, and the next step after landing. That is `close-step`.
- Which run policy applies, such as the land mode. That is `run-policy`.
- Batch landing and replaying onto a new base. That is `land-batch`; it should call this operation, not copy it.
- Group lanes. They still leave commits to landing.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[run loop] --> BR1[replay copy]
    B2[commit, sign] --> BR2[replay copy]
    B3[landing screen] --> BR3[replay copy]
    B4[landing replay, pr] --> BR4[replay copy]
    BR1 & BR2 & BR3 & BR4 --> BB[branch + some run fields]
  end
  subgraph After
    A1[run loop] --> OP[orchestrate: materialize a run<br/>grouping, signing, worktree guard,<br/>replay, CommitPer, BranchHead, save]:::new
    A2[commit, sign] --> OP
    A3[landing screen] --> OP
    A4[landing replay, pr] --> OP
    OP --> AB[branch + run record agree]
  end
  classDef new stroke-width:3px
```

Move the replay into one orchestration operation. A caller says what it wants: the grouping (or keep the last one),
whether to sign, and whether the worktree must go first. The operation does the rest and leaves the branch and the run
record in agreement. The worktree safety check moves with it, so the rule "never replay over edits the run did not
checkpoint" lives in one place. `cli` keeps flag parsing, prompts, and printing.

**Why this way.** Patching the four CLI copies to also set `BranchHead` fixes today's bug, but the next copy drifts the
same way. Making the reset tolerate any replayed head weakens the guard against a worker that commits on its own. One
deep operation fixes the bug and gives `close-step` and `land-batch` one place to call.

**Why `high` complexity.** The work reasons about git branch state across a live worktree, resume, and the
worker-commit guard, and a surface fix can pass tests while a resume still rewinds history.

**Why `high` risk.** It rewrites run branches and saves the run record on every commit path, and today's tests cover
each copy apart, not the resume that exposes the bug.
