# Phase 4 handoff: Run groups in lanes

## Done

- Added `implement.teams` to `ImplementConfig` and `ProfileConfig`, embedded defaults, and validation: at least `1`,
  default `1`. Profiles can set it. Config tests cover defaults, layers, profiles, and rejection.
- Added `GroupState` and `LaneState` to `Run`, with save/load tests. Group lanes hydrate their session maps on load, and
  `LaneState.Nits` carries lane review notes to the run when the lane lands.
- Added group execution in `internal/orchestrate/group.go`:
  - The loop starts a group at its first phase when `teams > 1`; `teams = 1` keeps the sequential path.
  - Every group phase gets a lineup up front, saved in the roster, so no picker opens while lanes run.
  - `Group.Base` is the last run checkpoint, or the run base when there is none.
  - Each phase gets a lane worktree at `.good-vibes/worktrees/<slug>-p<n>` on branch `<run-branch>-p<n>`.
  - A work queue runs up to `teams` lanes; a freed slot starts the next pending phase.
  - A stopped lane halts its siblings after their current task. The first reason stops the run.
  - Resume skips done lanes and restarts the others from their saved positions in their existing worktrees, with a fresh
    round budget.
- Split lane state access behind `lane` accessors. Group lanes own a `LaneState`; the sequential lane reads the run
  record. Group lanes resolve their own adapters and Herdr runner. Herdr agent roles include the phase, and feedback
  files are per phase (`feedback-p<n>.md`); worker, verify, handoff, and reviewer logs already carried the phase.
- Added the sibling rule to worker and phase-fix prompts.
- Implemented landing in design order:
  - Untick the lane's tasks against the design at `Group.Base`, three-way merge the lane tree into the run worktree,
    re-tick the phase's tasks in the run tree, and write one checkpoint per phase with summed duration, cost, and
    tokens.
  - Remove the lane worktree and branch after the checkpoint is saved. `Group.Landed` saves after each phase, so a
    resume between landings starts at the next lane.
  - Run verify once on the combined tree, call `materialize()` for real-commit modes, then advance to the next phase
    (including another group).
  - A merge conflict or failed combined verify stops the run.
- Added `gitx.Repo.FileAt(rev, path)` for reading the base design without a checkout, with a test.
- Updated `docs/concepts/orchestrated-runs.md` with parallel groups, lanes, landing, and the verify-safety note, and
  `docs/reference/config.md` with `implement.teams` and profile support. Regenerated `docs/llms.txt`.

## Deviations

- The sequential lane still reads the `*Run` record through lane accessors instead of owning a `LaneState`. Only group
  lanes own `LaneState`. This keeps a sequential run's `state.json` byte-identical and the white-box runner tests
  unchanged, which the design also requires. The design's Approach section now describes the accessor split.
- Group lanes resolve their own adapters and Herdr runner instead of sharing the runner's. A group can pick a different
  lineup for each phase, and a Herdr runner is tied to one worktree. The design's Approach section now says this.
- Added `LaneState.Nits` beyond the original struct. Landing appends lane nits to `run.Nits`; without the field a
  resumed group would lose the earlier lanes' notes. The design's State section now includes it.
- A merge conflict stops without writing the conflicted tree to the run worktree. The design's landing step says to
  write it and start an integration round; integration rounds are phase 5. Keeping the last clean tree makes resume
  usable until then. Phase 5 must re-run the merge and apply the conflicted tree when it starts the integration round.
- `implement.teams` is read live from config; it is not copied into `RunSettings`. A group already in flight is fixed
  once its lanes exist, but a group the run has not reached uses the current config value on resume.

## Open issues

- Phase 5 must replace the conflict and combined-verify stops:
  - `Group.Round` exists but is unused. Count integration rounds against `max_rounds`.
  - On a conflict, `Group.Landed` points at the lane that failed to land. Its worktree is still present, its design is
    already unticked, and later lanes still have their worktrees. Re-run `MergeTrees(Group.Base, runTree, laneTree)` to
    recover the conflicted tree and file list, then write the conflicted tree to the run worktree and start the
    integration round.
  - On a combined verify failure, `Group.Landed == len(Group.Lanes)`, every lane worktree is removed, and the run
    worktree holds the combined tree.
  - Handoffs for landed phases are in the run worktree; the unlanded lane's handoff is in its own worktree.
- Phase 6 still owns lane visibility and cleanup:
  - `status`, `watch`, and the dashboard do not show lane positions or lane ticks yet. `Run.Group.Lanes` has the data.
  - `commit` does not yet refuse a run with unlanded lanes.
  - `done` does not yet remove leftover `<slug>-p<n>` worktrees/branches or lane checkpoint refs. Landing removes the
    lanes it lands; a crash after the checkpoint save but before lane removal can leave one behind.
- The e2e smoke change still needs its two-lane group.

## Files touched

- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gitx/worktree.go`
- `internal/gitx/gitx_test.go`
- `internal/orchestrate/group.go` (new)
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/plan.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/review_test.go`
- `internal/runner/runner.go`
- `internal/runner/runner_test.go`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `docs/llms.txt`
- `changes/parallel-phases/design.md` (clarified lane state, group adapters, and `LaneState.Nits`)

## Next-phase notes

- Phase 5's integration prompt should carry the conflicted files or failed verify output, the group's phase names, and
  their handoffs. Approval writes an `integrate-<group>` checkpoint filed under the group's last phase, and the worker
  is the last phase's lineup.
- Reuse the `MergeTrees` result in the current conflict path rather than reimplementing the merge. The current stop
  happens before `ResetToTree`, so the conflicted tree is still available.
- After integration passes, keep the existing landing tail: clear the group, advance to the next phase (or finish), and
  update the docs.
- Phase 6 can read `Group.Landed`, `Group.Lanes`, and each lane's `Phase`/`Task`/`Status` for status, watch, and the
  commit guard. `gitx.RemoveLaneWorktrees` already removes leftover lane worktrees and branches.
- Tests run: `go test ./internal/orchestrate/ ./internal/gitx/ ./internal/runner/ ./internal/cli/`,
  `go test -race ./internal/orchestrate/`, `go test ./internal/docs/`, `go build ./...`,
  `golangci-lint run ./internal/orchestrate/... ./internal/gitx/... ./internal/runner/...` (0 issues),
  `good-vibes docs lint`, and `rumdl check` on the two changed docs.

## Run log

- Mode:
- Checkpoints: task-9, task-10, task-11, task-12, task-13
- Verify: passed
- Rounds used: 1 of 2
- Nits:
  - phase 4 review: internal/orchestrate/lane.go:850: use l.feedbackName() instead of "feedback.md" so phase review
    fixes in a parallel group clean up their feedback file.
  - phase 4 review: internal/orchestrate/group.go:590: joinPhrases formats three items as "A and B, and C" because the
    len=2 base case uses "and"; use strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1] instead.
