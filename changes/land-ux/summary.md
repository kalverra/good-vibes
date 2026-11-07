---
slug: land-ux
run: 20261107-174415-land-ux
outcome: done
generated: 2026-11-07T18:17:36Z
---

# Run summary: land-ux

## Outcome

- Status: done
- Branch: land-ux
- Final verdict: opencode:top approved (blockers: 0, nits: 5)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 27m6s
- Cost: $0.86
- Input tokens: 22664789
- Output tokens: 180630
- Cache read tokens: 20949348

## Phases

### Phase 1: Replay before landing, preflight inspection, and safe checkout/merge recovery in `gitx` and `cli`

Tasks:

- [x] Add `InspectLanding`, `BlockerKind`, and stash helpers in `internal/gitx/land.go`, run `replayForLanding` before the landing prompt in `internal/cli/land.go` so `run.Branch` is always committed and unlocked, and run `backupMainTreeCopy` on both `merge` and `checkout` (including in `good-vibes commit`).
- [x] Add recovery actions in `internal/cli/land.go` for overwriting stale `changes/<slug>/` files (with backup to `main-backup`) and stashing/popping conflicting dirty files, with unit and CLI integration tests covering dirty change folders, overlapping code edits, and 3-way conflicts.

Phase totals: 2 checkpoints, 10m2s, $0.33, 6235156 input / 62415 output / 5508430 cache tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Interactive landing and recovery TUI

Tasks:

- [x] Add `tui.Land` in `internal/tui/land.go` (and `App.Land` hook for tests) with preflight status, live commit grouping toggle (`task` / `phase` / `squash`), `Merge` / `Switch to branch` / `Keep on branch` actions, and the in-place recovery view for dirty trees and merge conflicts, with TUI and CLI tests.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` to document the interactive landing screen, branch/merge options, commit-grouping toggle, and dirty-tree recovery flow.

Phase totals: 3 checkpoints, 17m5s, $0.53, 16429633 input / 118215 output / 15440918 cache tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open blockers: none

## Open nits

### final review

- `canCycle` reads only `cfg.Implement.Commit`, so `good-vibes commit <slug> --merge --sign` on a blocked landing still offers `p`, and cycling replays the branch unsigned. Pass the actual signed state into the screen, or record it on the run when `commit` replays.
- Recovery option labels count from `m.preflight` (`Overwrite N stale file(s)`, `Stash N ...`), not from `LandProblem.Files`. If a person edits files in another shell while the ready view is open and the blocker only appears on `Apply`, the recovery view lists the paths but labels them "Overwrite 0 stale file(s)". Derive the counts from the problem.
- `applyLand` replays and removes the run worktree before `landMode` validates `implement.final.land`, so a typo in the config mutates the repo (worktree removed, branch written) before the error. Validate the mode first.
- The keep path prints only `land: good-vibes commit <slug> --merge`; it does not mention `--checkout` or that the branch already holds the replayed commits (also noted in the phase-2 handoff).
- `docs/concepts/orchestrated-runs.md` still says "Dirty files the branch does not touch are counted and left alone" and describes the warning as edits that "overlap with `<branch>`". With the new checkout range, a file only the main checkout changed after the branch point also blocks a switch. Document the merge-versus-checkout difference in the preflight and "What landing protects" sections.
- `canCycle` reads only `cfg.Implement.Commit`. `good-vibes commit <slug> --merge --sign` on a blocked landing still offers `p`, and cycling replays the branch unsigned. Pass the actual signed state into the screen.
- The keep path prints only `land: good-vibes commit <slug> --merge`; it does not mention `--checkout` or that the branch already holds the replayed commits.
- `askLand` and the interactive fallback in `applyLand` are unreachable in production: `canLandScreen(interactive)` equals `interactive` whenever `App.Land` is nil, so the line prompt only runs through `AskLandForTest`. Delete it (and the test export) or comment why it stays.
- `docs/concepts/orchestrated-runs.md` still says "Dirty files the branch does not touch are counted and left alone" and describes the warning as edits that "overlap with `<branch>`". A switch now also blocks on files the main checkout changed after the branch point, and the ready view adds a "Switching to ... would need recovery" warning. Document that merge-versus-checkout difference in the preflight bullets and in "What landing protects"; point at the new warning in `docs/reference/commands.md` too.
- `canCycle` consults only `cfg.Implement.Commit`. `good-vibes commit <slug> --merge --sign` on a blocked landing still offers `p`, and cycling replays the branch unsigned. Pass the actual signed state into the screen.
