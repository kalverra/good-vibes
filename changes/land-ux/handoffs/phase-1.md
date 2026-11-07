# Phase 1 handoff: Replay before landing, preflight inspection, and safe checkout/merge recovery

## Done

- `internal/gitx/land.go` now has `BlockerKind` (`safe`, `stale-change`, `dirty-file`), `LandBlocker.Kind`, and
  `LandPreflight`. `Repo.InspectLanding(branch, changePrefix, startCopy)` classifies dirty files without touching the
  working tree: matches against the start copy or `BlobAt(branch, path)` become `SafeBackups`, other files under
  `changes/<slug>/` become `StaleChange`, other files the branch touches become `DirtyConflicts`, and dirty paths
  outside `HEAD...branch` increment `UnrelatedDirty`.
- Added `Repo.StashPaths(message, paths)` (`git stash push --include-untracked -m ... -- <paths>`) and
  `Repo.StashPop()`.
- `internal/cli/land.go` now runs `replayForLanding` before the landing prompt, so a checkpointed run that reaches
  `Done` always has real commits on `run.Branch` and its linked worktree removed, including when the person keeps the
  branch or `final.land = "none"`. `landDoneRun` is gone; `applyLand` calls `land` directly.
- `land` runs `InspectLanding` once for the prompts, then shares one backup path for both merge and checkout. Safe
  files and (after confirmation) stale change files move to `.good-vibes/runs/<id>/main-backup/`, and tracked paths
  are restored to `HEAD` before landing.
- Interactive recovery in the CLI:
  - Stale `changes/<slug>/` files prompt for overwrite with backup.
  - Conflicting code edits prompt to stash, then land, then pop; a failed pop warns that the branch landed and the
    stash is preserved.
  - A 3-way merge conflict offers switching to the run branch instead of exiting.
  - Non-interactive runs refuse with an error naming every blocking file and never move or stash a person's work.
- `good-vibes commit --merge` / `--checkout` inherit the same behavior because `commit` already calls `land`.
- Tests cover classification (`internal/gitx/land_test.go`), stash/pop, checkout backing up an untracked change
  folder, overwriting stale change files on merge and checkout, declining the overwrite, stashing overlapping code
  edits, a failed pop that keeps the stash, merge-conflict fallback to checkout, replay-before-`later`, and the
  non-terminal error path (`internal/cli/land_test.go`, `internal/cli/commit_test.go`).

## Deviations

- Recovery is prompt-based (`canAsk` / `ask`), not the Bubble Tea screen. The design assigns the TUI to phase 2, and
  the existing `applyLand` stdin prompt still drives `ask`. The stdout from `commit` and `applyLand` names what moved
  and what happened.
- Design §3 said the stash action covers `DirtyConflicts` "and `StaleChange` if not backed up." The implementation
  instead stops when the person declines the stale overwrite, matching the recovery view in §4, which offers
  overwrite for stale change files and stash for code conflicts. Declining either prompt leaves the tree untouched.
  The approach section was updated to describe this.
- `backupMainTreeCopy` gained an `overwriteStale bool` argument and now calls `InspectLanding` itself instead of
  `LandBlockers` plus a local `matchesStartCopy`. `land` therefore preflights twice (once to prompt, once to move).
  That is harmless in the single-process CLI, but phase 2 should compute preflight once and hand it to both the TUI
  and the landing action.
- Merge conflicts now return a typed `mergeConflictError` so `land` can offer the checkout fallback. Its `Error()`
  keeps the old message (including the `good-vibes commit <slug> --checkout` suggestion) for non-interactive callers
  and existing tests.

## Open issues

- Docs still describe the pre-phase-1 behavior. `docs/concepts/orchestrated-runs.md` says any non-matching file stops
  the landing and does not mention checkout backing up the change folder; `docs/reference/config.md` describes the
  `[m]erge` / `[c]heckout` / `[l]ater` prompt only. Phase 2's docs task must update both files (and
  `docs/reference/commands.md`) when the TUI lands.
- `applyLand` replays before validating `implement.final.land`. An invalid config value still removes the worktree
  and writes the branch before returning the config error. This is arguably useful (the work is committed) but the
  ordering is new.
- Real-commit runs (`implement.commit = "unsigned" | "sign"`) still skip `replayForLanding` entirely, so their
  worktree is not removed by `applyLand` and can still lock the branch. Phase 2 should confirm whether those runs
  remove their worktree before landing or need the same unlock path.
- The recovery prompts assume stdin is a terminal (`canAsk`). Tests inject `h.ask`; there is no `App.Land` hook yet.

## Next-phase notes

- Phase 2 adds `tui.Land` and the `App.Land` hook. Keep the existing `land` action as the single executor: the TUI
  should call `InspectLanding` for display, then call the same backup/stash/landing helpers rather than duplicate git
  logic.
- The preflight is the contract for the TUI: `SafeBackups` always proceed, `StaleChange` needs an overwrite choice,
  `DirtyConflicts` needs a stash choice, `UnrelatedDirty` is informational, and `FastForward` drives the "ready to
  fast-forward" header.
- To cycle commit grouping live, re-run `repo.Replay` on `run.Branch` after `removeWorktreeForReplay`. It is
  deterministic and does not touch the index or worktree.
- A failed merge already aborts and leaves the main tree clean, so the recovery view can safely offer "switch to
  branch" without an explicit abort step.
- Existing CLI tests drive landing with `h.ask` / `LandForTest`; keep non-TTY streams non-interactive so those stay
  deterministic.

## Files touched

- `internal/cli/commit_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/gitx/land.go`
- `internal/gitx/land_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 1.1s, test 11.1s; skipped: docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
