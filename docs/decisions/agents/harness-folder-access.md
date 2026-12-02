---
id: adr-harness-folder-access
title: Give harnesses access to good-vibes folders
type: decision
summary: Every session good-vibes opens in a run worktree gets read access to the main checkout from its launch flags, so no harness stalls on a folder prompt and no user config changes.
area: agents
touched:
    - ARCHITECTURE.md
    - internal/harness
    - internal/runner
    - internal/tui
related:
    - architecture
    - herdr
    - implement-sessions
    - orchestrated-runs
    - run-state
closed: "2026-12-02"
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

## Overview

A worktree session now carries its own read-only grant for the main tree in its launch flags. Each adapter derives the
main tree from `Request.Dir`, so batch turns, hosted panes, warm spares, and the dashboard attach all get it without a
new request field. OpenCode's grant needs environment, which now reaches every launch path.

```mermaid
flowchart LR
  REQ[Request.Dir] --> MT[mainTree + pathForms]
  MT -->|linked worktree| G[adapter grant]
  MT -->|main tree, bare repo, plain folder| NONE[no grant: argv unchanged]
  G --> CL["claude --settings: Read(//<main>/**)"]
  G --> AG["agy --settings: read_file(<main>) beside trustedWorkspaces"]
  G --> OC["opencode --standalone + OPENCODE_CONFIG_CONTENT"]
  OC --> ENV[Command.Env]
  ENV --> RUN["hc run ... -- env KEY=value"]
  ENV --> ATT[dashboard attach cmd.Env]
  CL --> S[harness session]
  AG --> S
  OC --> S
  S -->|reads| MAIN[main checkout: runs, changes, live change folder]
  S -->|edits| WT[worktree only]
  MAIN -.->|edit refused| S
  classDef grant stroke-width:3px
  G:::grant
```

## Consequences

**Easier:**

- Every session good-vibes opens in a worktree can read the run record and change folder without a prompt, so nobody has
  to fix harness config mid-run.
- A new harness grant is adapter-local: call `mainTree`/`pathForms` in the argv builder and every launch path inherits
  it.
- `Command.Env` is now a working seam through headless, hosted, attach, and warm-spare paths, so later env-based
  settings have somewhere to go.

**Harder:**

- Each adapter carries a harness-specific rule format that can drift with an upgrade. A schema change silently drops the
  grant, and the symptom is the old prompt.
- OpenCode worktree sessions start a private server per session because the shared service never sees the client's
  environment. That is startup cost per session.
- The warm-spare spec compares `Env` byte for byte, so the OpenCode config document must stay deterministic or spares
  get discarded needlessly.

**Revisit:**

- Whether a managed OpenCode config should be able to outrank the injected `external_directory` allow for
  symlink-spelled repository paths.
- Whether the Claude and agy rule forms still hold as those CLIs change their per-session settings schema.

## Alternatives considered

- **A new `Request` field carrying the main tree.** The runner and warm paths rebuild a fresh request and copy only a
  few fields, so the new field would be dropped on those paths. Deriving from `Dir` reaches them all.
- **`--add-dir` for Claude and agy.** It grants edits under the edit permission level, and a run's guards watch only the
  worktree. The proposal's read-only goal rules it out.
- **A persistent grant in user or project harness config.** It writes outside the repository, cannot name "this
  project's main checkout" without absolute paths that apply everywhere, and in agy would rewrite the trust list per
  worktree. A launch-time grant covers every good-vibes session and leaves nothing behind.
- **Each harness's allow-everything-outside switch.** It grants access to home and other repositories, far more than a
  run needs.
- **An OpenCode config file in the worktree.** It would appear as an untracked file the run stages.
- **Prefixing `env` inside the adapter.** It hides the binary from `run`'s missing-binary error and from the spare spec.
  `exec` can set the environment directly, so the prefix belongs in the runner.
- **OpenCode's shared background server.** It never sees the client's environment, so the injected config is ignored. A
  private server per session is the cost of an inline grant.

## Implementation notes

- The design's OpenCode document showed a single worktree `edit` allow, but the shipped one also allows the worktree's
  symlink-resolved spelling. Without it, the deny for the resolved main path would win for an unresolved `/var` worktree
  path on macOS. Everything still depends on rule order: every main-tree deny precedes the worktree allow, because
  OpenCode takes the last matching rule.
- The design left the agy read rule unproven against `trustedWorkspaces`. On agy 1.5.22 the `read_file` rule alone held;
  the main tree never had to join `trustedWorkspaces`. That check ran in the default accept-edits mode and proved reads
  only, not that a main-tree edit is refused.
- The Claude grant has argv and decoded-payload tests but no real-session proof. The phase 1 by-hand check (read without
  prompt, refused main-tree edit, worktree edit allowed) did not run. Only OpenCode's read, refused edit, worktree
  write, and ledger lookup were proven against the real CLI.
- Round 1 had three copies of the absolute-plus-resolve block, and a grant could cover only one spelling of a macOS
  path. `pathForms` in `internal/harness/access.go` is now the sole helper, used by `mainTree`, `agySettings`, and
  `opencodeGrant`. A later rule for a folder must call it rather than re-derive the two spellings.
- OpenCode limit: config loaded after `OPENCODE_CONFIG_CONTENT` wins. This machine's managed
  `/Library/Application Support/opencode/opencode.json` sets `external_directory: * ask`, so a path OpenCode deems
  external can still prompt. A normal run worktree is inside the main tree, which OpenCode treats as the project root,
  so the common case is unaffected; a repository reached through a symlinked path can hit it.
- `Command.Env` semantics are narrow by design: extra `KEY=value` entries on top of the inherited environment, and an
  empty `Env` keeps the old argv and `exec` environment exactly.

## Follow-ups

- Run the phase 1 Claude check by hand in a real run worktree: a session reads `<main>/.good-vibes/runs/<id>` with no
  prompt, a write to the main tree is refused, and a write inside the worktree succeeds. If it fails, treat the Claude
  grant as inert and record that in the docs.
- Run the agy main-tree edit refusal under the default edit mode, since the recorded check used `accept-edits` and only
  showed reads working.
- Decide whether `docs/concepts/implement-sessions.md` should warn that a managed OpenCode config loaded after the
  injected document can outrank `external_directory` for symlink-spelled repository paths.
- Add a repeatable integration check that launches each harness with the grant in a temp worktree and asserts a
  main-tree read succeeds, so a settings-schema upgrade that drops a grant fails a test instead of a run.

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: the spare is adopted when its "start command" matches, and `Env` is
  now part of that command. The dashboard attach text is unchanged. (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: it covers Herdr setup, telemetry, and warm spares. The `env` prefix is internal to
  the runner's `hc run` call, and OpenCode's newest-session usage lookup still holds with `--standalone`.
  (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — still true: the saved run record and read model are unchanged. The dashboard edit only
  passes `Env` to the attach command. (claude@claude-sonnet-5-5)
