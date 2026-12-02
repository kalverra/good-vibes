# Task 1 notes

## Done

- Added `mainTree` in `internal/harness/access.go`: it reads a worktree's `.git` file, resolves `gitdir` and
  `commondir`, and returns the main tree plus its symlink-resolved form when they differ. A main tree, a bare
  repository, a missing file, or a common dir not named `.git` returns nil.
- Added `claudeSettings`, called from `claudeArgs`, so `Run` and `Start` append
  `--settings {"permissions":{"allow":["Read(//<main>/**)"]}}` for every main-tree path only when `Dir` is a linked
  worktree.
- Tested `mainTree` against a real `git worktree add` layout, a main tree, a plain folder, a handcrafted bare
  repository, a relative `gitdir`, a symlinked main path, and an unreadable common dir.
- Tested Claude's argv in both `Run` and `Start`: the grant appears for a worktree dir and is absent for a main-tree
  dir, and the decoded allow rules are all `Read` rules that resolve to the main tree.

## Deviations

None. The design's two-form return holds for the paths the helper derives; when git writes an already-resolved
`gitdir` (as it does under macOS `/var`), only that one form exists, and the tests assert resolution rather than a
fixed pair.

## Open issues

The Claude grant is unproven against the installed CLI. The by-hand check that a real Claude session reads the main
tree without a prompt, refuses a main-tree edit, and still edits the worktree belongs to this phase and has not run
yet.

## Next-phase notes

- `agySettings` still takes only `dir`; that task will need `mainTree` in the same payload as `trustedWorkspaces`.
- `claudeSettings` appends the flag after `claudePermissionArgs` and before the prompt. Keep the argv order pinned
  when adding rules for other harnesses.

## Commit

Grant Claude read access to the main tree

A run worktree sits inside the main tree, so a worker needs to read the run record and change folder that live
outside its own folder. The grant is a read rule rather than `--add-dir` so a session cannot edit the main tree.
