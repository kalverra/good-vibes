---
slug: harness-folder-access
status: implementing
created: "2026-12-02"
summary: Every session good-vibes opens in a run worktree gets read access to the main checkout from its launch flags, so no harness stalls on a folder prompt and no user config changes.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-02T15:19:03Z"
area: agents
amends:
    - architecture
complexity: medium
risk: medium
---

# Give harnesses access to good-vibes folders

## Context

A run works in a worktree nested inside the main checkout, under `.good-vibes/worktrees/`. Its lane siblings sit beside
it, and the run record lives in the main checkout's `.good-vibes/runs/`. The live change folder and the reference copy
of the branch are in the main checkout too. So one folder holds everything a run might need to read: the main checkout.

A session started in the worktree treats the worktree as its root. Claude Code and OpenCode gate paths outside it, so a
read of the main checkout prompts. In a batch turn that prompt is a denial; in a hosted pane it stalls the run until a
person answers. agy already gets the worktree pre-trusted through its launch settings, but nothing names the main
checkout.

The fix by hand is three config formats with three meanings: OpenCode permission rules, Claude Code allow rules, and
agy's workspace list. Most people meet it mid-run, when an agent stops on a prompt.

```mermaid
flowchart LR
  ADAPTER[adapter] -->|worktree only| H[harness session]
  H -->|read main checkout| PROMPT[prompt or denial]
  PROMPT --> P[person fixes config by hand]
  classDef hurt stroke-width:3px,stroke-dasharray:4 4
  PROMPT:::hurt
```

## Goals and non-goals

**Why now:** worktrees are where runs happen by default, so the first run with a new harness walks into these prompts.
OpenCode's claude-agent provider makes it worse: it uses OpenCode's permissions, not Claude Code's, so a Claude grant
does not carry over.

**Success looks like:**

- Every session good-vibes opens in a worktree can read the main checkout without a prompt: batch turns, hosted panes,
  warm spares, and the dashboard's attach.
- The grant is read-only. A session still cannot edit the main checkout without the harness's usual approval.
- No file outside the repository changes. The grant lives in the launch command and ends with the session.
- A session started in the main checkout gets no extra flags.

**Non-goals:**

- Persistent install or remove of grants in user or project harness config. Sessions good-vibes opens cover runs; a
  person who starts a harness by hand inside a worktree can attach from the dashboard instead.
- Editing Claude Code's private trust file or agy's saved trust list.
- Access to home, to other repositories, or to anything outside the main checkout.
- Changing what a run may edit. This is about reading folders, not about checkboxes, commits, or protected paths.
- The generic adapter. Its argv template is the person's to write.
- Making `.good-vibes/` visible to ignore-aware search tools. Runs are gitignored on purpose; that is a separate
  problem.

## Decision

Each adapter adds a read-only grant for the main checkout to the session it launches, whenever the session's folder is a
linked worktree.

```mermaid
flowchart LR
  subgraph Before
    A1[adapter] -->|worktree| H1[harness]
    H1 -.->|prompt| M1[main checkout]
  end
  subgraph After
    A2[adapter] -->|worktree plus read grant| H2[harness]
    H2 -->|reads| M2[main checkout]:::new
  end
  classDef new stroke-width:3px
```

The adapter finds the main checkout from the worktree's git metadata, so no caller passes anything new and every launch
path gets the grant. Each harness gets its native form: an allow rule in Claude Code's per-session settings, a
permission rule in OpenCode's injected config, and the extra workspace in agy's per-session settings.

**Why this way.** A persistent install reaches sessions a person starts by hand, but it writes user config outside the
repository, cannot name "this project's main checkout" without listing absolute paths that apply in every repository,
and in agy would rewrite the trust list on every worktree. Each harness's "allow everything outside" switch grants far
more than a run needs. A launch-time grant scoped to one folder covers every session good-vibes opens and leaves nothing
behind.

**Amends architecture:** the harness-adapters section gains folder access as part of what an adapter owns, because a
turn now carries its own read grant instead of relying on a person's config.

**Why `medium` complexity:** three harnesses express the grant differently, and OpenCode takes config through the
environment, which the hosted runner does not pass today. The worker must keep the grant read-only in each format.

**Why `medium` risk:** nothing persists past the session, so a bad grant is undone by the next launch. Tests can check
the argv and config each adapter builds, but only running a harness proves it honors a rule, and a rule that grants
edits would let a turn change the main checkout outside the run's guards.
