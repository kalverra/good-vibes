# Task 5 notes

## Done

- Added `--all` to `good-vibes uninstall`. The plan now moves `.good-vibes/` from keep to remove, and apply unregisters
  every linked worktree under `.good-vibes/worktrees/` through `gitx` before deleting the folder.
- Planned and removed the managed `gv-*` and legacy `good-vibes-*` user skill stubs in every existing harness folder,
  pruning empty stub folders and keeping a stub without the managed marker.
- Planned and removed the user config folder (from `config.DefaultUserPath`) and the user cache folder. Added
  `App.UserConfigDir` and `App.UserCacheDir` seams so tests never touch the real folders.
- Made `--all` skip the repo plan outside a git repo, and print the Homebrew, Go, and `mise` binary removal commands
  after apply, after an empty plan, and in a dry run.
- Documented `--all` in the command reference, the getting-started guide, and the command's long help. Added tests for a
  dry run, repo and user removal, worktree unregistration, and an outside-repo run.

## Deviations

- The design named `os.UserConfigDir()/good-vibes` as the user config folder. The binary actually reads the folder that
  holds `config.DefaultUserPath`, which is `~/.config/good-vibes` on macOS rather than Application Support. Uninstall
  now uses that folder, and the design text is corrected.
- `planUninstall` became a method that takes `all`, and a separate `planUserState` builds the user-level items, because
  the user folders need the app's home and directory seams. The design's plan-types snippet is corrected.
- User-level items carry an absolute `Full` path so one plan and one apply loop cover both repo and user state. The
  design prose still describes the two areas separately.

## Open issues

- None.

## Next-phase notes

- This is the last phase. The close-out should name the `--all` behavior, the worktree unregistration, and the three
  binary removal commands.
- `mise uninstall good-vibes` is the printed hint; it matches the tool name and leaves version selection to `mise`.

## Commit

feat(uninstall): Add --all to remove user state

Taking good-vibes back out should also clear the runtime state and the user-level
setup, not just the repo files. --all unregisters stopped worktrees before
deleting .good-vibes, removes managed user stubs plus the user config and cache,
works outside a repo, and prints the binary removal commands instead of deleting
a package manager's file.
