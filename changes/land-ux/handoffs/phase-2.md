# Phase 2 handoff: Interactive landing and recovery TUI

## Done

- `internal/tui/land.go` adds `tui.Land`, a Bubble Tea screen with:
  - A header naming the change, run, branch, current checkout, commit count, and active grouping.
  - A preflight status line for fast-forward/merge, matching change files backed up to `main-backup`, overlapping local
    edits with their paths, and the count of unrelated dirty files.
  - `Merge`, `Switch to branch`, and `Keep on branch` actions with `↑`/`↓`/`enter` and `m` / `c` / `b` / `esc`
    hotkeys.
  - `p` cycles `task` → `phase` → `squash`, calls the replay callback, and updates the commit count live.
  - An in-place recovery view that lists each blocking file and offers `o` overwrite stale change files, `s` stash
    conflicting edits, `c` switch to the branch after a merge conflict, `r` re-check, and `b`/`esc` keep.
- `internal/cli/cli.go` adds the `App.Land` hook, matching `App.Preview`, so tests can drive the screen without a
  terminal.
- `internal/cli/land.go` adds `landSession`, which feeds the screen a `tui.LandPreflight` mirror, opens on the ready view
  for `ask`, lands configured `merge`/`checkout` modes directly when clean, and opens on the recovery view when the first
  attempt returns a `tui.LandProblem`. The session is the only thing that calls git: `InspectLanding`, `StashPaths`,
  `backupMainTreeCopy`, `applyLandMode`, and `StashPop` all stay behind `landSession` methods, and the TUI never imports
  `gitx`.
- The grouping toggle persists `run.CommitPer` through the store, disables itself for real-commit runs, and prints the
  replayed branch and commit count.
- `good-vibes commit --merge|--checkout` opens the same screen on an interactive terminal and keeps the old `land`
  executor on non-terminals.
- Landing completion prints the merged/checked-out result, any backup move, and `next: good-vibes close <slug>` when the
  branch landed.
- Tests: eight TUI tests cover the ready view, commit-grouping cycle, overwrite recovery, stash recovery, merge-conflict
  switch, recheck, keep, and enter-to-choose. Five CLI tests cover the screen's merge choice, configured-mode direct
  landing, stale-change recovery with a backed-up file, merge-conflict recovery by switching, and grouping replay.
- Docs: `docs/concepts/orchestrated-runs.md` documents replay before the choice, the ready screen, recovery keys, and
  the protected-file rules; `docs/reference/commands.md` documents the landing screen for `implement` and `commit`; and
  `docs/reference/config.md` points at the new flow from `final.land`.

## Deviations

- `r` re-check is only offered when a stale or conflicting file blocks the landing. A merge conflict already aborts and
  leaves the tree clean, so there is nothing to fix and a recheck would only retry the same merge; the design's state
  diagram still allows a direct retry through `ApplyLand`.
- Configured `merge`/`checkout` modes run the landing first and open the screen only after it returns a problem, rather
  than preflighting, deciding the mode is blocked, and opening the recovery view. The result is the same screen with the
  same `LandProblem`, and it avoids duplicating the executor's decision in two places.
- The TUI uses its own `LandPreflight` and `LandProblem` types instead of importing `gitx`. The CLI copies blocker paths
  and the backup directory into them. This keeps `internal/tui` independent of git, like `tui.Pick` is independent of
  the config store.
- `l` also keeps the branch, alongside `b` and `esc`, because phase 1's prompt used `l` for later and existing habits
  should keep working.
- `p` is disabled while the recovery view is open. Changing grouping is a ready-view decision; recovery is about the
  working tree, and a replay would not clear a blocker.

## Open issues

- `applyLand` still replays before validating `implement.final.land`. An invalid value removes the run worktree and
  writes the branch before returning the config error. This is unchanged from phase 1 and is arguably useful because the
  work is committed.
- The executor preflights more than once per attempt: `landPending` calls `preflight`, then `backupMainTreeCopy` calls
  `InspectLanding` again. That is deliberate in the sense that the action re-checks right before touching files, but a
  landing can display a preflight that is slightly older than the action's.
- Real-commit runs (`implement.commit = "unsigned"` or `"sign"`) remove their worktree at the end of the run
  (`TestRunRemovesWorktreeWhenCommitsAreReal`), so their branch is unlocked and the switch action works. The screen
  disables the grouping cycle for them because a replay would rewrite signed commits.
- If a future path keeps a linked worktree on `run.Branch`, both `Switch to branch` and `commit --checkout` will fail
  with git's own "already checked out" error. Nothing in the current flow reaches that state.
- The keep action still prints only `land: good-vibes commit <slug> --merge`. It does not mention `--checkout` or that
  the branch already holds replayed commits, which is a small discoverability gap.

## Next-phase notes

- This is the last phase. The change is ready for `close`: `changes/land-ux/closeout.md` should name the ready screen,
  the grouping toggle, and the recovery actions, and link `docs/concepts/orchestrated-runs.md#landing-when-a-run-ends`
  and `docs/reference/commands.md#landing-screen`.
- When closing, `good-vibes done` removes leftover run and lane worktrees and the checkpoint refs. Confirm it also
  handles the branch being checked out in the main tree after a switch landing.
- If a later change revisits landing, the seam is `landSession.apply` → `landPending` → `backupMainTreeCopy`,
  `applyLandMode`, and `repo.StashPaths`. Recovery actions stay in `landSession`, so the TUI remains a pure state
  machine and a new front end can reuse the same executor.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/commit.go`
- `internal/cli/export_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/tui/land.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
