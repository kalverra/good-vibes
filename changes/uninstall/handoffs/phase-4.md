# Phase 4: Phase 4: Full uninstall with `--all`

## Done

### Task 5: Add `--all` to `good-vibes uninstall`: extend the plan and apply steps to unregister stopped worktrees under `.good-vibes/worktrees/` and remove `.good-vibes/`, remove managed user-level skill stubs across harness folders (keeping foreign files), remove user config and cache directories, allow `--all` outside a git repo, and print the Homebrew, Go, and `mise` binary removal commands; test `--all` with `--dry-run`, stopped worktrees, user stubs, user config/cache, and outside-repo runs, and document `--all` in `docs/reference/commands.md` and `docs/guides/getting-started.md`.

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

### Task 5

- The design named `os.UserConfigDir()/good-vibes` as the user config folder. The binary actually reads the folder that
  holds `config.DefaultUserPath`, which is `~/.config/good-vibes` on macOS rather than Application Support. Uninstall
  now uses that folder, and the design text is corrected.
- `planUninstall` became a method that takes `all`, and a separate `planUserState` builds the user-level items, because
  the user folders need the app's home and directory seams. The design's plan-types snippet is corrected.
- User-level items carry an absolute `Full` path so one plan and one apply loop cover both repo and user state. The
  design prose still describes the two areas separately.

## Open issues

### Task 5

- None.

## Next-phase notes

### Task 5

- This is the last phase. The close-out should name the `--all` behavior, the worktree unregistration, and the three
  binary removal commands.
- `mise uninstall good-vibes` is the printed hint; it matches the tool name and leaves version selection to `mise`.

## Files touched

- `docs/guides/getting-started.md`
- `docs/reference/commands.md`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/reference.go`
- `internal/cli/uninstall.go`
- `internal/cli/uninstall_test.go`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: gv-fix reused, lint 3.9s, markdown reused, changed: docs/reference/commands.md, test 58.5s, test-runs 1m19.7s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
