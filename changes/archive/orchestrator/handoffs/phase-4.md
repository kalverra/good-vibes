# Phase 4 handoff — orchestrated runs

## Done

- `implement --mode` runs presets `simple`, `balanced`, `intense`, and `extreme`, custom modes that extend a
  preset, and tier-to-model maps per harness.
- A run creates or reuses `.good-vibes/worktrees/<slug>` on `gv/<slug>`, copies the change folder, and records
  branch, base, position, sessions, and checkpoints in `.good-vibes/runs/<id>/state.json`.
- The per-task loop re-reads the design, runs the worker, resets agent ticks and commits, runs verify, runs
  reviewers in parallel on the diff since the last checkpoint, merges feedback, and ticks plus checkpoints on
  approval.
- Phase ends ask for the handoff, append a run log (mode, checkpoints, verify, rounds, nits), and have
  reviewers check it. Deviations go back into the design through the worker prompt.
- Stops on max rounds, harness error, call timeout, and max run duration. `--resume` reattaches the worktree,
  keeps feedback, and gives the current task a fresh round budget.
- `status`, `design`, `done`, and plain `implement` read or guard the worktree while a run is unfinished.
  Transcripts and verdicts land under `.good-vibes/runs/<id>/`.
- Docs: `docs/concepts/orchestrated-runs.md`, plus updates to the commands and config references, the
  implement skill, the README, and `docs/llms.txt`.
- Dogfood: a committed copy of the repo ran a one-task docs change with `--mode balanced` through Claude Code.
  Worker (sonnet) wrote the note; reviewer (opus) found one nit; verify passed; the binary ticked the box,
  wrote one checkpoint, appended the run log, and archived the change with `good-vibes done`. `check` passed.

## Deviations

- No `internal/runner` package. Headless is the only runner and the harness seam already spawns processes; a
  second seam with one adapter would be a pass-through. Herdr is the first real second adapter.
- Reviewers run with the `edit` permission, not a harness read-only mode. A harness sandbox refused a verdict
  write outside the worktree, and Claude's plan mode blocks the file entirely. The loop points the reviewer at
  a path inside the worktree, archives the file to the project run folder, and enforces no project changes by
  comparing the worktree tree before and after, resetting any difference and stopping.
- Reviewer sessions are keyed per phase (or per task), but `reviewer_session = "task"` uses the task's
  position within its phase; phase start clears every reviewer key, so there are no collisions.
- Handoff reviewers check once. Blockers are appended to the handoff rather than looping; the handoff is
  documentation, and a loop there would burn rounds without changing code.
- `max_rounds` is per task per attempt. A resume resets the current task's round count, so a person can raise
  the limit and continue. The stop reason and round are kept in state for `status`.
- Main-tree protection covers *unfinished* runs, not just running ones. A stopped run still owns its worktree,
  so `design` and `done` keep refusing until it is resumed or abandoned.
- `implement.commit = "unsigned"` and `"sign"` replay every checkpoint after each approval, so the branch has
  real commits during the run. Replay stamps each commit with the checkpoint time, which makes repeated
  commits deterministic.
- Snapshots parent `HEAD`; the branch does not move for checkpoints. Trees are cumulative, so replay needs
  only the tree list.
- The first dogfood run (against an uncommitted tree) failed as designed: reviewers blocked a note that
  described a missing flag and page. That run is why the docs say to start from a clean tree.

## Dogfood findings fixed here

- The embedded implement skill changed but its golden file did not. Verify caught it in the first attempt,
  the worker regenerated it, and the golden file is now updated in the repo.
- Reviewer writes were denied when the verdict path was in the main run folder, outside the worktree. Fixed by
  writing inside the worktree and archiving the file.
- `git add -A -- . ':(exclude).good-vibes'` fails when `.good-vibes` is ignored. `StageAll` now runs
  `git add -A -- .` and unstages `.good-vibes`, so run state stays out of a snapshot even without a
  `.gitignore`.

## Open issues

- No lock file. Two `implement --mode` processes can race on the same change; the state check only blocks the
  common sequential case.
- Worktrees start from `HEAD`. Only the change folder is copied, so uncommitted source or docs edits are
  invisible to the run. Commit first or keep the tree clean.
- Pushing and opening a draft PR are not implemented; the run leaves the branch and `good-vibes commit` writes
  it.
- A reviewer with edit capability can still run destructive shell commands. The tree check catches project
  edits, not side effects outside the worktree.
- `good-vibes` is often not on the worker's PATH. The dogfood worker could not run `docs lint` or `check`;
  projects that want that should put the binary on PATH and list it in `verify`.
- Reviewer and handoff-review output goes to transcripts only, so the terminal shows one progress line per
  turn rather than their reasoning.
- Herdr notifications, TUI, and the herdr runner are later milestones.

## Files touched

- `internal/orchestrate/mode.go`, `run.go`, `session.go`, `verify.go`, `review.go`, `prompt.go`
- `internal/orchestrate/state.go`, `commit.go` and their tests
- `internal/change/todo.go` (`SetTaskDone`, `RevertTicks`) and tests
- `internal/implement/implement.go` (`Validate` extracted) and tests
- `internal/gitx/gitx.go`, `worktree.go`, `commit.go` (replay dates, tree reset, stage all) and tests
- `internal/config/config.go`, `defaults.toml`
- `internal/cli/implement.go`, `change_cmds.go`, `done.go`, `cli_test.go`, tests
- `internal/templates/testdata/golden/skills/implement/SKILL.md`, skill copies
- `docs/concepts/orchestrated-runs.md`, `docs/concepts/implement-sessions.md`,
  `docs/reference/commands.md`, `docs/reference/config.md`, `README.md`, `docs/llms.txt`
- `good-vibes.toml` (verify command)

## Next-phase notes

Milestone 5 adds site starters, hook snippets, and herdr display/notification. The orchestrated loop has one
natural extension point for herdr: `runner` becomes real when agents run in panes instead of child processes.
Milestone 6 adds the herdr runner and a TUI. A lock file and a `--run <id>` resume are the smallest
reliability follow-ups here.
