# Task 6 notes

## Done

- The "Folder access" table in `docs/concepts/implement-sessions.md` gains OpenCode's form: `opencode --standalone` with
  its rules in `OPENCODE_CONFIG_CONTENT`.
- A paragraph explains the rule order (external-directory allow, main-tree edit deny, worktree edit allow) and why the
  last matching rule wins.
- The same paragraph names the `--standalone` cost: a private server starts per session because the shared service never
  sees the client's environment, while the turn's usage still reaches `opencode_ledger`.
- The table's Claude and agy rows now start their code span with the binary, and the `--add-dir` mention is plain prose,
  clearing the phase 1 `names-flags` errors that `good-vibes check harness-folder-access` reported.

## Deviations

None.

## Open issues

The docs still do not mention that a managed OpenCode config loaded after `OPENCODE_CONFIG_CONTENT` can outrank the
injected `external_directory` allow for a path OpenCode deems external. Task 5 recorded this as the design's "harness
ignores the rule" risk, which is a prompt rather than damage. Worth a line if a real user hits it.

## Next-phase notes

- The section now lists all four adapters, so a later harness grant only adds a row and a note.
- Keep flag spans from starting with `--` alone; the `flags` vocabulary only knows good-vibes CLI flags, so write
  `claude --settings` or plain prose instead.

## Commit

Document OpenCode's folder grant and its cost

Operators need to know where a worktree session's grant lives and that a standalone session starts a private server.
The section now names both, alongside the rule order that keeps the worktree writable.
