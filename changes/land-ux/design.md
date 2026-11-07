# Design: Guided landing screen and recovery at the end of a run

## Context

- When an orchestrated run finishes (`internal/cli/implement.go`), `runOrchestrated` closes the dashboard, dumps
  `summary.md` to stdout, and calls `c.applyLand(dir, cfg, run, interactive)` (`internal/cli/land.go`).
- `applyLand` calls `askLand`, which reads a raw line from stdin: `Land <branch>? [m]erge / [c]heckout / [l]ater`.
- Three structural flaws make this step fail in everyday use:
  1. **Replay happens too late.** `replayForLanding` removes the run worktree and builds commits on `run.Branch` only
     when the user answers `m` or `c`. Choosing `l` (or hitting an error before replay) leaves the work in hidden
     checkpoint refs with the linked worktree still locking `run.Branch`.
  2. **`checkout` never backs up the change folder.** `landMerge` calls `backupMainTreeCopy` (`internal/cli/land.go`),
     which moves untracked or modified main-tree files that match `run.ChangeCopy` or the branch blob into
     `.good-vibes/runs/<id>/main-backup/`. `landCheckout` skips `backupMainTreeCopy` completely, so untracked
     `changes/<slug>/{proposal,design}.md` files in the main checkout cause `git checkout <branch>` to fail every time.
  3. **Any dirty-tree mismatch is a fatal exit.** If a file in `changes/<slug>/` was edited in the main tree (for
     example, accepting a proposal or tweaking `design.md` before a resume), or if another file touched by the run has
     unstaged changes, `backupMainTreeCopy` returns an error and the CLI exits non-zero. There is no preflight check, no
     option to overwrite stale change files or stash local edits, and no retry loop.

```mermaid
flowchart LR
  Done[Run finishes] --> Summary[Print summary.md]
  Summary --> Prompt["bufio: [m]erge / [c]heckout / [l]ater"]
  Prompt -->|m| ReplayM[Remove worktree & replay branch]
  ReplayM --> Backup[backupMainTreeCopy]
  Backup -->|mismatch| Exit1[Fatal error & exit]
  Backup -->|ok| Merge[git merge]
  Merge -->|conflict| Exit2[Abort & fatal exit]
  Prompt -->|c| ReplayC[Remove worktree & replay branch]
  ReplayC --> Checkout["git checkout (no backup)"]
  Checkout -->|untracked change folder| Exit3[Fatal error & exit]
```

## Approach

### 1. Replay the branch before asking how to land

As soon as a checkpointed run reaches `Done` in `applyLand` (before opening the landing prompt), remove the run worktree
and replay the checkpoints onto `run.Branch` using the run's grouping (`per-task` by default).

- `run.Branch` immediately holds real commits and is no longer locked by a linked worktree, even if the user chooses to
  keep the branch for later or cancels the prompt.
- Changing commit grouping (`task`, `phase`, or `squash`) in the landing UI simply re-runs `repo.Replay` (`commit-tree`
  - `update-ref`), which is deterministic and touches neither the index nor the working tree.

### 2. Preflight inspection (`internal/gitx/land.go`)

Add a non-destructive preflight check on `gitx.Repo` so the UI and CLI know what will happen before running `git merge`
or `git checkout`:

```go
// BlockerKind classifies why a dirty main-tree file blocks landing.
type BlockerKind string

const (
	// BlockerSafe matches the run's start copy or the branch blob and can be
	// moved to main-backup automatically.
	BlockerSafe BlockerKind = "safe"
	// BlockerStaleChange is a dirty file inside changes/<slug>/ whose hash
	// differs from both the start copy and the branch.
	BlockerStaleChange BlockerKind = "stale-change"
	// BlockerDirtyFile is any other modified or untracked file in the main
	// tree that the branch also touches.
	BlockerDirtyFile BlockerKind = "dirty-file"
)

// LandPreflight summarizes how branch will land into the main checkout.
type LandPreflight struct {
	CurrentBranch  string
	Branch         string
	FastForward    bool
	SafeBackups    []LandBlocker
	StaleChange    []LandBlocker
	DirtyConflicts []LandBlocker
	UnrelatedDirty int
}

func (r *Repo) InspectLanding(branch, changePrefix string, startCopy map[string]string) (LandPreflight, error)
```

`InspectLanding` uses `CurrentBranch()`, `IsAncestor("HEAD", branch)`, `LandBlockers(branch)`, and `dirtyPaths()` to
classify every dirty file:

- Files touched by `HEAD...branch` that match `startCopy` or `BlobAt(branch, path)` go to `SafeBackups`.
- Remaining blockers under `changePrefix` (`changes/<slug>/`) go to `StaleChange`.
- Remaining blockers outside `changes/<slug>/` go to `DirtyConflicts`.
- Dirty paths not in `HEAD...branch` increment `UnrelatedDirty` (git leaves these untouched during a clean merge or
  checkout).

### 3. Shared backup and recovery actions (`internal/cli/land.go` & `internal/gitx/land.go`)

- **Backup on both `merge` and `checkout`:** Both `landMerge` and `landCheckout` run `backupMainTreeCopy` first, so
  `SafeBackups` (such as the untracked `changes/<slug>/` copy that started the run) are moved to
  `.good-vibes/runs/<id>/main-backup/` and restored in the index before either `git merge` or `git checkout` runs.
- **Overwrite stale change files:** When the user confirms overwriting stale `changes/<slug>/` files,
  `backupMainTreeCopy` moves `StaleChange` files into `main-backup/` alongside `SafeBackups` (so nothing is ever deleted
  without a backup) and restores tracked paths before landing.
- **Stash and restore conflicting edits:** Add `Repo.StashPaths(message string, paths []string) error`
  (`git stash push --include-untracked -m <msg> -- <paths...>`) and `Repo.StashPop() error`. When the user chooses to
  stash conflicting edits, the CLI stashes `DirtyConflicts`, lands the branch, and attempts `git stash pop` (reporting
  clearly if the pop needs manual resolution while leaving the landing intact). Declining the stale-change overwrite
  stops the landing instead of falling back to a stash, so the change-folder edits stay in place untouched.

```mermaid
stateDiagram-v2
  [*] --> Replay: Run Done
  Replay --> Preflight: InspectLanding
  Preflight --> ReadyScreen: Open TUI (or auto-land if clean & configured)
  ReadyScreen --> ApplyLand: User picks Merge or Switch to branch
  ReadyScreen --> KeepBranch: User picks Keep on own branch
  ReadyScreen --> Replay: User cycles commit grouping (task / phase / squash)
  ApplyLand --> Landed: Clean fast-forward, merge, or checkout
  ApplyLand --> RecoveryScreen: Blocked by StaleChange, DirtyConflicts, or MergeConflict
  RecoveryScreen --> ApplyLand: Overwrite stale change files (backed up)
  RecoveryScreen --> ApplyLand: Stash blocking files & retry
  RecoveryScreen --> ApplyLand: Re-check after manual fix (r)
  RecoveryScreen --> SwitchBranch: Switch to run branch instead (on 3-way conflict)
  RecoveryScreen --> KeepBranch: Keep on own branch with tailored instructions
  SwitchBranch --> Landed
  KeepBranch --> [*]
  Landed --> [*]
```

### 4. Interactive Landing TUI (`internal/tui/land.go`)

Add a focused Bubble Tea screen `tui.Land(ctx context.Context, opts LandOptions) (*LandResult, error)` using the same
visual styles (`internal/tui/styles.go`) as `tui.Pick`:

- **Header:** Change slug, run ID, branch name, current checkout branch, commit count + active grouping (`per task`,
  `per phase`, `squash`), and a preflight status line:
  - `✓ Ready to fast-forward into <current>` (or `✓ Ready to merge into <current>`).
  - `ℹ N matching change file(s) will be backed up to .good-vibes/runs/<id>/main-backup/`.
  - `⚠ N file(s) in <current> have local edits that overlap with <branch>` (listing the paths).
- **Main options (`↑/↓` or hotkeys, `enter` to confirm):**
  1. **Merge into `<current>`** (`m`) — merges `<branch>` into `<current>` and stays on `<current>`.
  2. **Switch to branch `<branch>`** (`c`) — checks out `<branch>` in the main workspace so the work sits on its own
     branch.
  3. **Keep on branch `<branch>` without switching** (`b` / `l` / `esc`) — leaves `<current>` untouched with all commits
     on `<branch>`.
  - Pressing `p` cycles commit grouping (`task` → `phase` → `squash`) and invokes a callback to re-replay `run.Branch`
    and update the commit count live.
- **Guided recovery view (inside the same TUI):**
  - If `Merge` or `Switch` is selected while `StaleChange` or `DirtyConflicts` are non-empty, or if `MergeBranch`
    returns 3-way merge `conflicts`, the callback returns a structured `LandProblem` to the TUI instead of exiting.
  - The TUI displays the exact files and why they blocked landing, and offers context-appropriate recovery actions:
    - `Overwrite N stale file(s) in changes/<slug>/ (backed up to main-backup) and retry` (shown when only `StaleChange`
      blocks).
    - `Stash N conflicting local file(s), land <branch>, and pop stash` (shown when `DirtyConflicts` block).
    - `Switch to branch <branch> instead` (shown when a 3-way merge into `<current>` had code conflicts).
    - `Re-check working tree` (`r`) after fixing files in another shell.
    - `Keep on branch <branch> and exit` (`b` / `esc`).
- **Clear completion output:** When `Land` exits, the CLI prints what happened (for example,
  `merged <branch> into <current> (3 task commits)`, any backup or stash path, and the next command
  `good-vibes close <slug>` or exact `git` commands when kept on its own branch).
- **Configured `implement.final.land = "merge" | "checkout"`:** When `land` is configured to `merge` or `checkout` and
  there are no blockers, it lands without opening the TUI. If a blocker or conflict stops it and the session is
  interactive, it opens the TUI directly in the recovery view instead of failing with a fatal exit.
- **`good-vibes commit <slug>` integration:** `commit` uses the same `backupMainTreeCopy` for both `--merge` and
  `--checkout`, and on an interactive terminal opens the recovery screen if `--merge` or `--checkout` hits a blocker.

**Rejected alternatives:**

- **Keeping `askLand` as a stdin line prompt with more letters.** A raw line prompt cannot show preflight file lists,
  cycle commit grouping, or transition cleanly into recovery options without scrolling the terminal.
- **Auto-stashing without asking.** Silently stashing and popping around a merge can leave half-applied stash conflicts
  in the user's working tree when they did not expect git to touch their unstaged work.

## Verification

- **Git preflight and backup unit tests (`internal/gitx/land_test.go`, `internal/cli/commit_test.go`):**
  - `InspectLanding` classifies matching start-copy files as `BlockerSafe`, modified `changes/<slug>/` files as
    `BlockerStaleChange`, overlapping code files as `BlockerDirtyFile`, and untouched dirty files as `UnrelatedDirty`.
  - `landCheckout` backs up untracked and modified `changes/<slug>/` files that match `ChangeCopy` before checking out
    `<branch>`, succeeding where it previously failed.
  - Overwriting `StaleChange` moves those files to `.good-vibes/runs/<id>/main-backup/` and completes the merge or
    checkout.
  - Stashing `DirtyConflicts` lands the branch and pops the stash back onto the working tree.
  - Replay runs before the landing choice, so choosing `Keep on branch` (`later`) still leaves `run.Branch` with its
    replayed commits and removes the run worktree.
- **TUI unit tests (`internal/tui/tui_test.go`):**
  - Renders the landing screen with preflight status, commit count, and options (`Merge`, `Switch to branch`,
    `Keep on branch`).
  - Pressing `p` cycles `task` → `phase` → `squash` and updates the displayed commit count.
  - Triggering a blocked merge transitions to the recovery view with the blocking file list; choosing `Overwrite` or
    `Stash` invokes the recovery action and finishes cleanly; pressing `r` re-runs preflight.
  - Non-interactive runs skip the TUI and print tailored next-step instructions.
- Run `good-vibes check`, `good-vibes docs lint`, `go test ./...`, and `golangci-lint run ./...`.

## Risks

- **Stash pop conflicts after landing.** If a user's local dirty edits in `DirtyConflicts` conflict with the landed
  branch when `git stash pop` runs, `git stash pop` exits non-zero and leaves conflict markers while keeping the stash
  entry. The recovery helper will detect a failed pop, report that `<branch>` landed and the stash is preserved in
  `git stash list`, and return without aborting the completed landing.
- **Removing the worktree before the user picks a landing option.** Replaying checkpoints requires removing the linked
  worktree first so `run.Branch` is unlocked. `removeWorktreeForReplay` already verifies that the worktree tree matches
  the last checkpoint before removing it, so no uncheckpointed work can be lost.
- **Tests that drive `implement` via piped stdin.** Existing CLI tests that write `"m\n"`, `"c\n"`, or `"l\n"` to a
  non-terminal stdin or inject a test hook must remain deterministic. Add an injectable `Land` hook on `cli.App`
  (matching `App.Preview`) and keep non-TTY streams non-interactive.

## TODO

Effort: medium (requires careful handling of git worktree/index/stash edge cases and an interactive TUI state machine
across `gitx`, `tui`, and `cli`)

### Phase 1: Replay before landing, preflight inspection, and safe checkout/merge recovery in `gitx` and `cli`

Effort: medium (git index, worktree removal, backup, and stash semantics must preserve user edits across every failure
mode)

- [x] Add `InspectLanding`, `BlockerKind`, and stash helpers in `internal/gitx/land.go`, run `replayForLanding` before
      the landing prompt in `internal/cli/land.go` so `run.Branch` is always committed and unlocked, and run
      `backupMainTreeCopy` on both `merge` and `checkout` (including in `good-vibes commit`).
- [x] Add recovery actions in `internal/cli/land.go` for overwriting stale `changes/<slug>/` files (with backup to
      `main-backup`) and stashing/popping conflicting dirty files, with unit and CLI integration tests covering dirty
      change folders, overlapping code edits, and 3-way conflicts.

### Phase 2: Interactive landing and recovery TUI

Effort: medium (models the landing and in-place recovery state machine in Bubble Tea and wires it into `implement` and
`commit`)

- [x] Add `tui.Land` in `internal/tui/land.go` (and `App.Land` hook for tests) with preflight status, live commit
      grouping toggle (`task` / `phase` / `squash`), `Merge` / `Switch to branch` / `Keep on branch` actions, and the
      in-place recovery view for dirty trees and merge conflicts, with TUI and CLI tests.
- [ ] Docs: update `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` to document the interactive
      landing screen, branch/merge options, commit-grouping toggle, and dirty-tree recovery flow.
