# Task 5 notes

## Done

- `opencodeGrant` builds the inline `OPENCODE_CONFIG_CONTENT` document from `mainTree(Dir)`: an `external_directory`
  allow and an `edit` deny for each main-tree path, then an `edit` allow for the worktree.
- `opencodeAdapter.args` returns the extra environment alongside the argv, and both `Run` and `Start` carry it; a
  worktree session also gets `--standalone`. A main-tree session keeps today's argv and environment.
- Tests pin the batch argv, the start argv, the decoded JSON rules and their order (the worktree allow comes after the
  main-tree deny), and the unchanged main-tree argv for both launch paths.
- By hand in the run worktree, a real OpenCode batch turn read `<main>/.good-vibes/runs/<id>` and
  `<main>/changes/harness-folder-access/design.md`, was refused a write to `<main>/.good-vibes/opencode-probe-main.txt`
  with `Permission denied: edit`, and wrote `opencode-probe-worktree.txt` inside the worktree.
- By hand in a fresh linked worktree, a standalone turn's session was the newest in `opencode session list`, and the
  OpenCode ledger returned its per-model usage and cost.

## Deviations

The worktree `edit` allow is emitted for both the given absolute path and its symlink-resolved form, matching the two
forms `mainTree` already returns for the main tree. On macOS a worktree under `/var` may be seen as `/private/var`, and
the deny for the resolved main path would otherwise win for the unresolved worktree path. The design's intent holds; the
JSON carries one extra allow rule when the two spellings differ.

## Open issues

This machine's managed config at `/Library/Application Support/opencode/opencode.json` is loaded after
`OPENCODE_CONFIG_CONTENT` and has `external_directory: * ask`. For a path OpenCode classifies as external, that ask
outranks the injected allow. A real run worktree is inside the main tree, which OpenCode treats as the project root, so
the main-tree reads are not external and the by-hand check passed. A repository reached through a symlinked path (a temp
folder under `/var`, for example) can still prompt on a main-tree read. This is the design's "harness ignores the rule"
risk, not damage.

`good-vibes check harness-folder-access` still reports `names-flags` errors for `--settings` and `--add-dir` in
`docs/concepts/implement-sessions.md`, left by the phase 1 docs task. The gate's `docs lint` check passes, so this task
did not touch it. The docs task should reword those spans or extend the flags vocabulary.

## Next-phase notes

- The docs task should add OpenCode's `--standalone` plus `OPENCODE_CONFIG_CONTENT` form to the "Folder access" table,
  and mention that a standalone session starts a private server.
- Keep the rule order: every main-tree edit deny must come before the worktree edit allow, because OpenCode takes the
  last matching rule.
- `opencodeGrant` reuses `opencodePathForms`, which returns the given and resolved worktree paths; keep the document
  deterministic so the warm spare's `Env` comparison does not discard spares needlessly.

## Commit

Grant OpenCode worktree sessions main-tree reads

OpenCode has no folder flag, and its shared server never sees the client's environment. A worktree session now runs
standalone with an inline config that lets it read the main tree, refuses main-tree edits, and keeps the worktree
writable.
