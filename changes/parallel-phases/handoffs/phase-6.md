# Phase 6 handoff: Status, watch, commit, and cleanup

## Done

- Made lanes visible in `status`:
  - `status <slug>` adds approved tasks from unlanded lanes to the design's done count. The count comes from each lane's
    task checkpoints and skips a task the run worktree already shows done, so a crash between ticking a landing and
    saving `Group.Landed` cannot double count.
  - The `status` table uses the same lane-aware progress.
  - `status <slug>` lists `group: <name>, <landed>/<total> lanes landed` and one line per lane with its status, phase,
    task, and round.
- Made lanes visible in `watch`:
  - The snapshot carries `Group.Lanes` and fills each lane's phase name and task count from the design.
  - The frame adds one row per running lane with its phase, task, round, and task text. Pending and finished lanes are
    omitted.
- Made lanes visible in the live dashboard:
  - Group lane events now carry a 1-based lane number.
  - The dashboard keeps one row per running lane under the plan, with phase, task, round, and task text. A lane's
    `handoff-done` event retires its row, and a stop or finish clears all rows.
- Added the `commit` guard in `internal/cli/commit.go`:
  - Refuses a run whose group is still integrating or has lanes that have not landed.
  - The error prints `good-vibes implement <slug> --run <id>` so the run can be resumed.
- Extended `done` cleanup in `internal/cli/done.go` with `Repo.RemoveLaneWorktrees`, so leftover `<slug>-p<n>` worktrees
  and branches are removed with the run worktree. Checkpoint refs and the merged run branch are still cleaned up as
  before.
- Added tests for lane ticks and positions in `status`, lane rows in `watch`, lane rows in the dashboard, lane-numbered
  events, the `commit` refusal, and `done` lane cleanup.
- Added a two-lane group named `scratch` to the `e2e-smoke` fixture. Phases now write separate files,
  `tmp/e2e/hello.txt` and `tmp/e2e/second.txt`, so they can run at once. Updated the all-done and bad-grammar variants
  and the fixture README.
- Updated `docs/reference/commands.md` for `status`, `commit`, and `done`, and `docs/concepts/orchestrated-runs.md` for
  lane observation, stop/resume, verify log names, commit refusal, and lane cleanup.

## Deviations

- Added `Event.Lane`, a 1-based lane number, beyond the design's "events carry the lane's phase". The phase alone cannot
  tell a group lane event from a run-level event, and the dashboard has to keep and retire rows per lane. The design's
  Settings, status, and cleanup section now says events carry the lane number and phase.
- `commit` also refuses `Group.Integrating`, not only unlanded lanes. An integration has not produced its landed
  checkpoint yet, so committing would replay an incomplete group. The design's Settings, status, and cleanup section now
  says this.
- `status` was also updated for the no-argument table, not only `status <slug>`. The table's TASKS column would
  otherwise disagree with the detail view while lanes run.
- The `e2e-smoke` phases were dependent: phase 2 edited and deleted the file phase 1 created. A lane starts at the group
  base and never sees its sibling's edits, so that fixture could not run with `teams = 2`. Phase 2 now writes its own
  file. Phase 1 task text is unchanged because the Go e2e test asserts it.

## Open issues

- `status` derives lane ticks from lane checkpoints. A crash after a lane ticks its own design but before it writes the
  checkpoint undercounts by that one task until the lane resumes and approves it again; the lane design still holds the
  tick, so it is not lost.
- `watch` and the dashboard show running lanes only. Pending lanes and lanes whose phase has no tasks appear when they
  start or send their handoff event.
- The two-lane `e2e-smoke` group was checked by parser/validation and the Go e2e test, but the Go test still runs with
  the default `teams = 1`. A real harness run with `[implement] teams = 2`, two `watch` lane rows, and a
  `commit --merge` history of one commit per group phase remains a manual check.
- `done` removes lane worktrees and branches with `RemoveLaneWorktrees`, which deletes lane branches even when they are
  unmerged. That is intended at close, after the run's landed checkpoints have been committed or discarded.

## Files touched

- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/commit.go`
- `internal/cli/commit_test.go`
- `internal/cli/done.go`
- `internal/orchestrate/event.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`
- `internal/watch/watch.go`
- `internal/watch/render.go`
- `internal/watch/watch_test.go`
- `test/e2e/implement/README.md`
- `test/e2e/implement/change/design.md`
- `test/e2e/implement/change/design-all-done.md`
- `test/e2e/implement/change/design-bad-grammar.md`
- `docs/reference/commands.md`
- `docs/concepts/orchestrated-runs.md`
- `changes/parallel-phases/design.md` (clarified lane event fields and the integration commit guard)

## Next-phase notes

- Phase 6 is the last TODO phase. The next step is the close-out, not more code.
- The close-out should record `Event.Lane`, checkpoint-derived lane ticks, the dashboard/watch lane rows, the `commit`
  guard, lane cleanup in `done`, the rewritten independent e2e tasks, and the docs updates.
- If the e2e fixture gains tasks, keep each lane on its own file so a `teams = 2` run lands without conflicts.
- Manual end-to-end check still worth running: install the fixture, set `implement.teams = 2`, run `implement`, watch
  two lane rows, then `commit --merge` and confirm `git log` shows one commit per group phase.
- Tests run: `go build ./...`,
  `go test ./internal/cli/ ./internal/tui/ ./internal/watch/ ./internal/orchestrate/ ./internal/gitx/ ./internal/docs/`,
  `go test -race ./internal/orchestrate/ ./internal/tui/ ./internal/watch/`, `go test -tags=e2e ./test/e2e/implement`,
  `golangci-lint run ./internal/cli/... ./internal/tui/... ./internal/watch/... ./internal/orchestrate/... ./internal/gitx/...`
  (0 issues), `good-vibes docs lint`, and `rumdl check` on the two changed docs.

## Run log

- Mode:
- Checkpoints: task-16, task-17, task-18, task-19
- Verify: passed
- Rounds used: 1 of 2
- Nits:
  - phase 4 review: internal/orchestrate/lane.go:850: use l.feedbackName() instead of "feedback.md" so phase review
    fixes in a parallel group clean up their feedback file.
  - phase 4 review: internal/orchestrate/group.go:590: joinPhrases formats three items as "A and B, and C" because the
    len=2 base case uses "and"; use strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1] instead.
