# Task 1 note

## Done

- Added `gitx.Repo.EnsureExcluded`, which appends repo-root-relative entries to `<common>/info/exclude` only when git
  neither ignores nor tracks them. Repeat calls add nothing and the file is not rewritten.
- `implement` now calls it before a session or an orchestrated run, but not for `--print`. Entries are prefixed with the
  project's path inside the repo, so a project in a subdirectory hides only its own run state.
- A failed exclude write prints a warning and the session or run still starts. A directory that is not a git repository
  is skipped silently.
- Covered no-init, already-ignored, tracked local file, repeat-call, and subdirectory cases in `internal/gitx`, plus
  session, orchestrated-run, and `--print` behavior in `internal/cli`.
- Updated the local layer line in `docs/concepts/configuration.md`.

## Deviations

- The markdown check rewrapped `docs/decisions/release/release-notes-from-adrs.md`; the content is unchanged.

## Open issues

- `EnsureExcluded` runs `check-ignore` and `ls-files` from the repo root because pathspecs resolve against the current
  directory. Entries themselves keep their leading slash so they stay anchored to the root.
- `implement` skips the call entirely when the project directory is not inside a git work tree, so a session outside git
  gets no warning.

## Next-phase notes

- Task 2 is untouched: `config.Options.LocalDir` and the run-worktree `verify` lookup are not implemented.
- The exclude lives in the common git dir, so every worktree of the repo already reads it. Phase 2's worktree `verify`
  can rely on that without writing anything else.
- `trial-mode` can reuse `gitx.Repo.EnsureExcluded` as its design plans, with the same root-relative path convention.

## Commit

feat(implement): exclude run state before a run

A repo that never ran init showed `.good-vibes/` and `good-vibes.local.toml` in git status, and the local file is where
an un-adopted repo keeps its checks. Writing both to the common `info/exclude` before a session or run starts keeps them
private without touching a tracked file or changing `--print`.
