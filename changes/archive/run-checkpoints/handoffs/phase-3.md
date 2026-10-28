# Phase 3 handoff — run checkpoints

## Done

- `internal/orchestrate` stores a run as `.good-vibes/runs/<id>/state.json`, written atomically. `New`,
  `Save`, `Load`, `Latest`, and `Active` are covered by tests.
- `internal/gitx` can create or reuse a worktree, remove it, stage and snapshot a tree under a hidden ref,
  diff since a checkpoint, list changed paths, and resolve a ref.
- `gitx.Replay` rebuilds a branch from a base and a list of `{Tree, Message}` plans. It creates commits with
  `commit-tree` and never touches the index.
- `orchestrate.CommitPlans` groups checkpoints by task, phase, or the whole run.
- `good-vibes commit <slug> --per task|phase|squash [--sign]` and `good-vibes sign <slug>` work and refuse a
  running run.
- `good-vibes init` now writes `.good-vibes/` and `good-vibes.local.toml` into `.gitignore`, creating the file
  or appending missing entries.
- Docs: `docs/reference/commands.md`, `docs/reference/config.md`, `README.md`, `docs/llms.txt`.

## Deviations

- The design did not name the `.gitignore` gap. `init` never wrote one, so snapshotting a fresh project would
  have included `.good-vibes/`. It was added as a phase 2 task before the code landed.
- Checkpoint commits parent `HEAD` and the branch does not move. Trees are cumulative snapshots, so replay
  depends only on the tree list, not on checkpoint parentage.
- Replay updates the branch ref without a compare-and-swap. Repeating the same plans is a no-op in effect,
  and a changed grouping or signing setting legitimately produces a new head.
- `RefHash` treats any non-zero `rev-parse --verify --quiet` as "ref missing". `--quiet` is only used for
  existence checks.
- `implement.commit = "unsigned"` and `"sign"` describe per-task real commits. This change reads the setting
  only for the signing default; the loop that writes the per-task commits arrives with the orchestrator.
- `sign` needs a configured signing key. It is covered by replay tests with signing off only; a real signed run
  needs the owner's key.

## Open issues

- `commit` falls back to the project directory when the run worktree is gone. If the branch is checked out in
  another worktree at that moment, `update-ref` moves it without updating that worktree's index. The next
  command there would show a diff. The loop and the commit command should not run together, and the run
  worktree is the normal case.
- A run whose state is corrupt blocks `Latest` for that change, because the store fails loudly rather than
  skipping the file. That is deliberate; a repair command can come later.
- `--per phase` assumes checkpoints arrive in non-decreasing phase order. It errors otherwise rather than
  guessing.

## Files touched

- `internal/orchestrate/state.go`, `state_test.go`, `commit.go`, `commit_test.go`
- `internal/gitx/worktree.go`, `worktree_test.go`, `commit.go`, `commit_test.go`, `gitx.go`
- `internal/cli/commit.go`, `commit_test.go`, `cli.go`, `init.go`, `cli_test.go`
- `internal/config/config.go`, `config_test.go`, `defaults.toml`
- `internal/fsx/fsx.go`
- `docs/reference/commands.md`, `docs/reference/config.md`, `README.md`, `docs/llms.txt`

## Next-phase notes

The orchestrator should: create a run with `Store.New`, call `EnsureWorktree` with `cfg.Change.BranchPrefix +
slug`, record `Base` from the worktree head, and save after each decision. Snapshot after the binary ticks a
task, then append a `Checkpoint` with the phase and task text. Reviewers get `worktree.DiffSince(previous
checkpoint commit)`. On approval, `implement.commit` decides whether to also replay a single plan immediately.
`good-vibes commit` stays the after-run command.
