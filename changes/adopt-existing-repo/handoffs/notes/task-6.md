# Task 6 note

## Done

- `projectDir` now walks up from the working directory to the nearest `good-vibes.toml` and stops at the git top-level. With no config it returns the git top-level, and outside git it returns the working directory.
- `init` resolves its folder through a new `initDir` that never walks up, so running `init` in a subfolder creates the project there.
- Added tests that run `check <slug>` from `changes/` and `changes/<slug>/`, a fallback test with no config, and an init-in-a-subfolder test.
- Updated the `--dir` flag text and regenerated the commands reference paragraph that documents the default.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The linked-worktree case falls out of the same rule: `projectDir` uses the git top-level of the current worktree, so a run worktree subfolder resolves to that worktree.
- `update` reads the same discovered root, so running it from a doc folder now maintains the project instead of creating files beside the docs.

## Commit

feat(cli): Find project root from subfolders

Running `check` from `changes/` treated that folder as the project and looked for `changes/changes/<slug>`. Walking up to the nearest config bounds the search to the git tree, while `init` stays on the working directory so it still creates a project where the person ran it.
