# Close-out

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

- Every session good-vibes opens in a worktree can read the run record and change folder without a prompt, so nobody
  has to fix harness config mid-run.
- A new harness grant is adapter-local: call `mainTree`/`pathForms` in the argv builder and every launch path inherits
  it.
- `Command.Env` is now a working seam through headless, hosted, attach, and warm-spare paths, so later env-based
  settings have somewhere to go.

**Harder:**

- Each adapter carries a harness-specific rule format that can drift with an upgrade. A schema change silently drops
  the grant, and the symptom is the old prompt.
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
- **Prefixing `env` inside the adapter.** It hides the binary from `run`'s missing-binary error and from the spare
  spec. `exec` can set the environment directly, so the prefix belongs in the runner.
- **OpenCode's shared background server.** It never sees the client's environment, so the injected config is ignored.
  A private server per session is the cost of an inline grant.

## Implementation notes

- The design's OpenCode document showed a single worktree `edit` allow, but the shipped one also allows the worktree's
  symlink-resolved spelling. Without it, the deny for the resolved main path would win for an unresolved `/var` worktree
  path on macOS. Everything still depends on rule order: every main-tree deny precedes the worktree allow, because
  OpenCode takes the last matching rule.
- The design left the agy read rule unproven against `trustedWorkspaces`. On agy 1.5.22 the `read_file` rule alone
  held; the main tree never had to join `trustedWorkspaces`. That check ran in the default accept-edits mode and proved
  reads only, not that a main-tree edit is refused.
- The Claude grant has argv and decoded-payload tests but no real-session proof. The phase 1 by-hand check (read
  without prompt, refused main-tree edit, worktree edit allowed) did not run. Only OpenCode's read, refused edit,
  worktree write, and ledger lookup were proven against the real CLI.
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
