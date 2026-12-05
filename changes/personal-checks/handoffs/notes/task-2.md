# Task 2 note

## Done

- Added `config.Options.LocalDir`. When set, `Load` reads `good-vibes.local.toml` from that folder while the user and
  project layers still come from `Dir`, and the local origin keeps the plain file name.
- `verify` sets it only when `verifyTarget` finds a run that owns the worktree. `localDir` is the main checkout's
  project folder that the run store already resolved, and every other command still loads from its own directory.
- Added `command.loadFromLocal`; `loadFrom` delegates to it with no local override, so existing callers are unchanged.
- Tests cover the config layer swap and a run worktree: `verify local-only` runs a check defined only in the main
  checkout's local file, and `config show` in the same worktree shows neither the local check nor a local `change.dir`.

## Deviations

- The design said `LocalDir` is `project` joined with the worktree-relative project path. Run worktrees are rooted at
  the project, so that path is always the worktree root and `project` (from `verifyRoots`) is already the main project
  folder. `verify` sets `LocalDir` to that value directly. Corrected the Approach sentence in `design.md`.
- The config layer keeps the local origin label as `good-vibes.local.toml` by displaying the path relative to
  `LocalDir`, so a worktree does not report an absolute path.

## Open issues

- A good-vibes project in a subdirectory still cannot be found from its run worktree: `verifyRoots` resolves the run
  store from the main repo root, not the project subdirectory. This task does not change that; when the store lookup
  fails, no local override is set either.

## Next-phase notes

- `Loaded.ChecksFrom` is not implemented. It can read `Origins` as-is; a local file found through `LocalDir` reports
  `local: good-vibes.local.toml`.
- The worktree `verify` path now sees local checks, so Phase 2 can show the same origins the gate sees.
- No docs changed for this task; the configuration doc line already describes the private local layer from Task 1.

## Commit

feat(verify): read local checks from main checkout

A worker's verify in a run worktree loaded only the project file, so checks kept in the main checkout's local file
were unknown while the gate ran them. Loading the local layer from the main project folder when a run owns the
worktree makes the worker run the same checks without widening local config for any other command.
