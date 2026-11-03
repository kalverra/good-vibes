# Phase 5 handoff: Integration rounds

## Done

- Added `internal/orchestrate/prompts/integration.md` and loaded it into the prompt set. The prompt carries the group's
  phase names, the conflicted files or failed combined verify output, the group's handoffs, prior-round feedback, and
  the proposal and design on the first turn.
- Replaced the phase 4 conflict and combined-verify stops with integration rounds in `internal/orchestrate/group.go`:
  - A merge conflict writes the conflicted tree into the run worktree. A failed combined verify leaves the combined tree
    in place.
  - The run worktree switches to the group's last phase lineup. A new integration clears worker and reviewer sessions; a
    resumed one keeps them.
  - Each round runs the worker, verify, and a task-scoped review. Verify failures and blockers write feedback and start
    the next round.
  - Approval writes an `integrate-<group>` checkpoint carrying the round's duration, cost, and tokens. A conflict also
    adds the lane's summed spend. The checkpoint is filed under the conflicted phase, or the group's last phase for a
    combined verify failure.
  - A conflict integration ticks the conflicted lane's tasks, appends its nits, removes its lane worktree, and advances
    `Group.Landed`.
  - Integration verify logs use `verify-integrate-<group>-r<n>.log`, so they never overwrite a lane's verify log.
- Added `GroupState.Integrating` and `GroupState.Problem` so a stopped integration resumes the same problem instead of
  trying to land the group again. `Group.Round` still bounds rounds during one invocation.
- A resume now resets `Group.Round`, giving integration the same fresh round budget as a sequential task or lane while
  keeping the saved problem and role sessions. This fixes the phase review blocker where a max-rounds stop deadlocked
  every resume.
- Added loop tests for a fixed conflict, a fixed combined verify failure, a max-rounds stop, and a resume after that
  stop, plus a template test and integration state save/load coverage.
- Updated `docs/concepts/orchestrated-runs.md` with the integration round workflow, checkpoint naming, round budget, and
  resume behavior.

## Deviations

- The design said every integration checkpoint is filed under the group's last phase. A conflict that lands before the
  last phase files its checkpoint under the conflicted phase instead; filing it under the last phase would put a later
  phase before earlier phase checkpoints and break `commit --per phase` ordering. The design's Integration rounds
  section now says this.
- Added `GroupState.Integrating` and `Problem` beyond the design's State block. Without them a stopped integration has
  no way to resume the conflicted tree and problem without re-running landing. The design's State block now includes
  them.
- The design said a resume continues the integration "from the saved round", which read as keeping the exhausted counter
  and deadlocked every resume. A resume now keeps the saved problem and sessions but starts a fresh round budget,
  matching sequential tasks and lanes. The design's Integration rounds section now says so.
- Integration always reviews with task scope, even under `review_cadence = "phase"`. It is not a task, and the phase
  reviews already ran in the lanes, so the integration diff is the only thing left to check.

## Open issues

- If the process dies after `ResetToTree` writes the conflicted tree but before `setIntegrationProblem` saves, the run
  worktree holds conflict markers without `Integrating` set. A resume then re-merges and can keep the markers instead of
  starting integration. The window is one state save wide.
- A group can approve more than one integration round, for example a conflict then a combined verify failure. The first
  checkpoint is `integrate-<group>`; later ones add `-2`, `-3`, and so on so refs never collide.
- A conflict before the group's last phase is covered by code and replay ordering, but the loop tests exercise a
  conflict on the last phase only.
- Phase 6 still owns lane visibility and cleanup. Integration checkpoints already live in `run.Checkpoints` and need no
  special commit handling.

## Files touched

- `internal/orchestrate/prompts/integration.md` (new)
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `docs/concepts/orchestrated-runs.md`
- `changes/parallel-phases/design.md` (clarified integration state, checkpoint phase, and resume budget)

## Next-phase notes

- Treat `integrate-<group>` checkpoints as ordinary entries in `run.Checkpoints`. They carry a phase, name, message,
  tree, and spend like a landed phase checkpoint; only the name differs.
- `Group.Integrating` and `Group.Problem` describe a stopped integration. `status` can show that state, and `commit`
  should refuse a group that is still integrating or has unlanded lanes.
- `finishConflictIntegration` removes the conflicted lane worktree after the checkpoint saves. A crash after that save
  but before removal leaves one behind, which `done` cleanup already handles with `RemoveLaneWorktrees`.
- Tests run:
  `go test ./internal/orchestrate/ ./internal/gitx/ ./internal/runner/ ./internal/change/ ./internal/config/`,
  `go test -race ./internal/orchestrate/`, `go test ./internal/docs/`, `golangci-lint run ./internal/orchestrate/...` (0
  issues), `good-vibes docs lint`, and `rumdl check` on `docs/concepts/orchestrated-runs.md`.

## Run log

- Mode:
- Checkpoints: task-14, task-15, phase-5-review-2
- Verify: passed
- Rounds used: 2 of 2
- Nits:
  - phase 4 review: internal/orchestrate/lane.go:850: use l.feedbackName() instead of "feedback.md" so phase review
    fixes in a parallel group clean up their feedback file.
  - phase 4 review: internal/orchestrate/group.go:590: joinPhrases formats three items as "A and B, and C" because the
    len=2 base case uses "and"; use strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1] instead.
