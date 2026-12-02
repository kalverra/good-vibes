# Task 2 notes

## Done

- `agySettings` now adds `"permissions":{"allow":["read_file(<main>)"]}` for every main-tree path beside
  `trustedWorkspaces`, only when `Dir` is a linked worktree.
- Tested agy in both launch paths: `Run` and `Start` carry the read grant for a worktree dir, and a main-tree dir keeps
  the old `trustedWorkspaces`-only payload.
- Ran one agy batch turn by hand in a real `git worktree add` folder: with the main tree named only by the `read_file`
  rule and not in `trustedWorkspaces`, agy read `<main>/changes/marker.txt` and returned its contents with no
  permission step. The read rule alone held; the `trustedWorkspaces` fallback was not needed.

## Deviations

None.

## Open issues

The by-hand run used agy's default edit mode (`--mode accept-edits`). It proves reads work, but nothing has yet shown
that a main-tree edit is refused.

## Next-phase notes

- `mainTree` already returns both the given and symlink-resolved main paths, so the OpenCode task can reuse it as is.
- If an agy upgrade starts prompting on main-tree reads again, add the main tree to `trustedWorkspaces` as the design
  says; the read rule alone worked on agy 1.5.22.
- `agySettings` emits `permissions` only when `mainTree` returns paths, so plain-folder and main-tree argv are unchanged.

## Commit

Grant agy worktree sessions main-tree reads

A worktree session needs the run record and change folder that live in the main tree. agy's `read_file` rule grants
reads without trusting the main tree as an editable workspace.
