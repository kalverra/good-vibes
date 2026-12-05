# Phase 1: Phase 1: Keep local checks private and visible to workers

## Done

### Task 1: Add `gitx.Repo.EnsureExcluded` and call it from `implement` before a session or run starts, not on `--print`, with `/.good-vibes/` and `/good-vibes.local.toml` prefixed by the project's path in the repo. A write error is a warning. Test it in scratch repos: no `init`, already ignored, tracked local file, subdirectory project, repeat call. Change the local layer line in `docs/concepts/configuration.md` to say it is kept out of git by `.gitignore` after `init`, or by `info/exclude` when `implement` starts.

- Added `gitx.Repo.EnsureExcluded`, which appends repo-root-relative entries to `<common>/info/exclude` only when git
  neither ignores nor tracks them. Repeat calls add nothing and the file is not rewritten.
- `implement` now calls it before a session or an orchestrated run, but not for `--print`. Entries are prefixed with the
  project's path inside the repo, so a project in a subdirectory hides only its own run state.
- A failed exclude write prints a warning and the session or run still starts. A directory that is not a git repository
  is skipped silently.
- Covered no-init, already-ignored, tracked local file, repeat-call, and subdirectory cases in `internal/gitx`, plus
  session, orchestrated-run, and `--print` behavior in `internal/cli`.
- Updated the local layer line in `docs/concepts/configuration.md`.

### Task 2: Add `config.Options.LocalDir` and set it in `verify` only when the worktree belongs to a run, to the main checkout's project dir. Test that `verify <name>` in a run worktree runs a check defined only in the main checkout's local file, and that `config show` there shows no local values.

- Added `config.Options.LocalDir`. When set, `Load` reads `good-vibes.local.toml` from that folder while the user and
  project layers still come from `Dir`, and the local origin keeps the plain file name.
- `verify` sets it only when `verifyTarget` finds a run that owns the worktree. `localDir` is the main checkout's
  project folder that the run store already resolved, and every other command still loads from its own directory.
- Added `command.loadFromLocal`; `loadFrom` delegates to it with no local override, so existing callers are unchanged.
- Tests cover the config layer swap and a run worktree: `verify local-only` runs a check defined only in the main
  checkout's local file, and `config show` in the same worktree shows neither the local check nor a local `change.dir`.

## Deviations

### Task 1

- The markdown check rewrapped `docs/decisions/release/release-notes-from-adrs.md`; the content is unchanged.

### Task 2

- The design said `LocalDir` is `project` joined with the worktree-relative project path. Run worktrees are rooted at
  the project, so that path is always the worktree root and `project` (from `verifyRoots`) is already the main project
  folder. `verify` sets `LocalDir` to that value directly. Corrected the Approach sentence in `design.md`.
- The config layer keeps the local origin label as `good-vibes.local.toml` by displaying the path relative to
  `LocalDir`, so a worktree does not report an absolute path.

## Open issues

### Task 1

- `EnsureExcluded` runs `check-ignore` and `ls-files` from the repo root because pathspecs resolve against the current
  directory. Entries themselves keep their leading slash so they stay anchored to the root.
- `implement` skips the call entirely when the project directory is not inside a git work tree, so a session outside git
  gets no warning.

### Task 2

- A good-vibes project in a subdirectory still cannot be found from its run worktree: `verifyRoots` resolves the run
  store from the main repo root, not the project subdirectory. This task does not change that; when the store lookup
  fails, no local override is set either.

## Next-phase notes

### Task 1

- Task 2 is untouched: `config.Options.LocalDir` and the run-worktree `verify` lookup are not implemented.
- The exclude lives in the common git dir, so every worktree of the repo already reads it. Phase 2's worktree `verify`
  can rely on that without writing anything else.
- `trial-mode` can reuse `gitx.Repo.EnsureExcluded` as its design plans, with the same root-relative path convention.

### Task 2

- `Loaded.ChecksFrom` is not implemented. It can read `Origins` as-is; a local file found through `LocalDir` reports
  `local: good-vibes.local.toml`.
- The worktree `verify` path now sees local checks, so Phase 2 can show the same origins the gate sees.
- No docs changed for this task; the configuration doc line already describes the private local layer from Task 1.

## Files touched

- `docs/concepts/configuration.md`
- `docs/decisions/release/release-notes-from-adrs.md`
- `internal/cli/cli.go`
- `internal/cli/implement.go`
- `internal/cli/implement_exclude_test.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/verify.go`
- `internal/cli/verify_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/gitx/exclude.go`
- `internal/gitx/exclude_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix reused, changed: changes/personal-checks/design.md, lint reused, markdown reused, test 5.1s, test-runs 15.7s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
