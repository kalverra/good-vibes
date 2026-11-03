# Design: Run independent phases in parallel

## Context

This design assumes `implement-profiles` and `review-cadence` have landed. Run settings are plain `[implement]` keys
that a profile can override, the loop reads no mode name, and review may run once per phase. Implement this change after
both close.

The pieces this change touches:

- `internal/change/todo.go`: `ParseTodo` reads `###` phase headings and checkbox tasks, and ignores prose. `Validate`
  checks the grammar. `SetTaskDone` and `RevertTicks` rewrite checkboxes by phase number and task text.
- `internal/orchestrate/run.go`: one `runner` drives the whole run. It holds everything a team would need its own copy
  of: `worktree`, `lastVerify`, task and handoff usage, and, through `r.run`, the position (`Phase`, `Task`, `Round`,
  `TaskText`), `Sessions`, `Pending`, and `Checkpoints`. `loop()` walks phases in order. `task()` runs worker, verify,
  review, and `approve()`. `approve()` ticks the box in the worktree's `design.md`, snapshots the tree to
  `refs/good-vibes/<slug>/task-<n>`, appends a `Checkpoint`, and calls `materialize()` for real-commit modes.
  `endPhase()` runs the handoff turn and folds it into the phase's last checkpoint.
- `internal/orchestrate/session.go`: worker and reviewer turns, verify, the review tree guard, and `feedback.md` in the
  run folder. Reviewer session keys come from `r.run.Sessions`.
- `internal/orchestrate/commit.go`: `CommitPlans` replays `run.Checkpoints` in order as a linear history. Each
  checkpoint's tree must contain every earlier checkpoint's work.
- `internal/gitx/worktree.go`: `EnsureWorktree(dir, branch, base)`, `Snapshot` (commit-tree with `HEAD` as parent),
  `DiffSince`, `Tree`, `ResetToTree`.
- `internal/runner/runner.go`: Herdr agent names come from the role and run id, so two workers in one run would collide.
- `internal/orchestrate/lock*.go`: one process holds a change. That stays true; teams are goroutines in that process.

Invariants that must survive:

1. Only the binary ticks boxes, writes checkpoints, and runs verify.
2. Checkpoints replay into a linear history where each tree is cumulative.
3. A run resumes from `state.json` after a crash or Ctrl-C at any point.
4. With no parallel group, or `teams = 1`, the run takes the same steps as today.

## Approach

### Marking groups in the TODO

A phase joins a group with a `Parallel: <name>` line directly under its heading, before its tasks:

```markdown
### Phase 3: Add the export command

Parallel: surfaces

- [ ] ...

### Phase 4: Add the dashboard panel

Parallel: surfaces

- [ ] ...
```

`ParseTodo` sets `Phase.Group`. Older binaries already ignore the line as prose. `Todo.Groups()` returns the phases that
share a group name, in design order. `Validate` adds two rules: a group has at least two phases, and a group's phases
are adjacent. A name reused for a second run of phases breaks adjacency and reports once. `good-vibes check` reports
these through the existing validation path.

We rejected a heading suffix such as `### Phase 3: Name [parallel]`. The phase name flows into prompts, commits, and the
dashboard, and every reader would need to strip the tag.

### Teams as lanes

A refactor comes first: split per-team state out of `runner` into a `lane`.

```go
type lane struct {
    r          *runner
    state      *LaneState // group lane only; nil uses the run record's Cursor
    groupIndex int        // index in Run.Group.Lanes, -1 for the sequential lane
    worktree   *gitx.Worktree
    usage      taskUsageTotals // and handoff usage, guarded by its own mutex
}

// Cursor is one lane's position and conversations. Run and LaneState embed it.
type Cursor struct {
    Phase, Task, Round      int
    TaskText, Verify, Pending string
    PhaseReview             bool
    Sessions                map[string]string
    Checkpoints             []Checkpoint
    Nits                    []string
}
```

`task()`, `approve()`, `endPhase()`, `workerTurn()`, `review()`, `runVerify()`, and the feedback file become lane
methods. A sequential lane uses the run record's `Cursor` and edits the run worktree; a group lane owns a `LaneState`
and its own worktree. One `cur()` accessor returns the right cursor, so one loop serves both. `Run` embeds `Cursor`
without a tag, so its JSON fields stay flat; only their order in `state.json` changes. `runner` keeps its `run` and
`worktree` fields as the sequential lane's pointers, so the white-box tests that build a runner directly stay unchanged.

`runner` keeps state saving behind one mutex, and events, reporting, and display calls behind another. The sequential
lane uses the runner's adapters. Each group lane resolves its own adapters and Herdr runner, because every phase in a
group can have a different lineup; each harness call is already independent, and session ids live in lane state.

### State

`Run` gains:

```go
Group *GroupState `json:"group,omitempty"` // nil outside a parallel group

type GroupState struct {
    Name   string      `json:"name"`
    Base   string      `json:"base"`   // checkpoint commit every lane branched from
    Lanes  []LaneState `json:"lanes"`  // one per phase in the group, design order
    Landed int         `json:"landed"` // lanes merged into the run worktree
    Round  int         `json:"round"`  // integration round
    // Integrating and Problem let a resume continue a stopped integration
    // instead of landing the group again.
    Integrating bool                `json:"integrating,omitempty"`
    Problem     *IntegrationProblem `json:"problem,omitempty"`
}

// IntegrationProblem is the input to an integration round: conflicted files,
// failed verify output, or both.
type IntegrationProblem struct {
    Conflicts []string `json:"conflicts,omitempty"`
    Verify    string   `json:"verify,omitempty"`
}

type LaneState struct {
    Cursor                  // lane-local checkpoints are not replayed; nits fold into the run when it lands
    Status           string // pending, running, done, stopped
    Branch, Worktree string
}
```

`run.Checkpoints` stays the replay list. Lane checkpoints are private: they drive the lane's own diffs and resume, and
their refs live under `refs/good-vibes/<slug>/p<n>/task-<m>`.

### Running a group

When `loop()` reaches the first phase of a group and `implement.teams > 1`:

1. Pick roles for every phase in the group up front, so no picker opens while lanes run.
2. Snapshot the run worktree to `refs/good-vibes/<slug>/group-<name>-base` and set `Group.Base` to that commit. The
   run's base commit can lack the change folder, which is often uncommitted on the main tree; the snapshot always has
   it.
3. Start up to `teams` lanes. Each lane gets a worktree at `.good-vibes/worktrees/<slug>-p<n>` on branch
   `<run-branch>-p<n>`, created at `Group.Base`. The change folder comes with it because it is in the base tree.
4. Each lane runs today's per-phase loop: tasks, then `endPhase()` with the handoff. It ticks boxes in its own
   `design.md` so its own next-task lookup works. When a lane finishes, the next pending phase in the group starts.
5. When every lane is done, land the group.

The worker prompt gains one rule in a lane: the sibling phases are running elsewhere and their tasks are off-limits, the
same way later tasks already are. Only group lanes get the rule; with `teams = 1` the prompts match a design without
`Parallel:` lines.

Herdr agent names gain the phase (`worker-p3`) so panes do not collide. Transcript, verify, and feedback file names gain
`p<n>` where they do not have it already.

If a lane stops (max rounds, harness error, run limit), the other lanes finish their current task, save, and halt. The
run stops with the first lane's reason. Resume restarts every lane that is not `done` from its saved position, in its
existing worktree. Ctrl-C cancels all lanes through the shared context.

### Landing a group

Landing runs in the run worktree, one lane at a time in design order. Each landing first resets the run worktree to the
last landed tree, `Group.Base` or the newest checkpoint, so a crash mid-landing replays that landing:

1. In the lane's final tree, untick the boxes the lane ticked since `Group.Base`. Ticks then never conflict in
   `design.md`; worker edits to the design still merge like any file.
2. Three-way merge the lane's final commit into the run worktree's current tree with `Group.Base` as the merge base,
   using `git merge-tree --write-tree --merge-base`. This touches no worktree and needs git 2.40 or newer. The run
   checks the version when a group starts and stops with a clear message if git is older.
3. On a clean merge, reset the run worktree to the merged tree, tick the lane's tasks, snapshot one checkpoint for the
   phase, and add it to `run.Checkpoints`. The checkpoint carries the summed duration, cost, and tokens of the lane's
   tasks and handoff. Then remove the lane worktree and branch, and increment `Landed`.
4. On a conflict, write the conflicted tree to the run worktree and start an integration round (below).

After every lane lands, run verify once on the combined tree. A failure also starts an integration round. Once verify
passes, `materialize()` writes real commits in those commit modes, and the loop moves to the phase after the group.

So a group lands as one commit per phase, not per task. Per-task trees are not cumulative across lanes, so they cannot
be replayed in a line. `--per task` shows a group's phases as single commits.

### Integration rounds

An integration round is a worker turn in the run worktree. Its prompt carries the conflicted files or the failed verify
output, the group's phase names, and their handoffs. Then verify runs and the reviewers check the diff since the last
landed checkpoint, like a task. Approval writes a checkpoint named `integrate-<group>`, filed under the phase the round
resolves: the group's last phase for a combined verify failure, and the conflicted phase when a conflict lands before
the group's last phase, so checkpoint replay stays in design order. `Group.Round` counts rounds against `max_rounds`,
and resets when an integration finishes, so each problem in a group gets its own budget. When it runs out, the run stops
with the problem saved. A resume continues that integration with a fresh round budget and does not land the group's
lanes again. The worker is the one in the group's last phase lineup.

### Settings, status, and cleanup

- `implement.teams`: integer, default `1`, at least `1`. Profiles can set it. `teams = 1` runs group phases one after
  another in the run worktree, exactly as today.
- `status <slug>` adds lane ticks from `Group.Lanes` to the counts it reads from the run worktree, and lists each lane's
  position.
- `watch` and the dashboard show one active row per running lane. Lane events carry the lane's number and phase, so a
  display can keep the rows separate.
- `commit` refuses a run with any group in flight: lanes that have not landed, an integration, or a combined verify that
  has not passed. It prints the resume command.
- `done` removes leftover `<slug>-p<n>` worktrees and branches with the run worktree.

### Rejected options

- **Merge each lane as soon as it finishes.** This catches conflicts earlier, but landing order would depend on timing,
  and replays would differ between runs. Design order keeps replays the same every time.
- **Cherry-pick each lane task onto the run branch.** This keeps per-task commits but turns one conflict into many, and
  gives reviewers diffs that no lane ever saw.
- **Run the first lane in the run worktree.** This saves one worktree but makes landing asymmetric and complicates
  resume.

## Verification

- `go test ./...` and `golangci-lint run` pass; `good-vibes docs lint` is clean.
- Parser: a `Parallel:` line sets the group. A one-phase group, a split group, and a reused name fail validation. A TODO
  without the line parses as today.
- Lane refactor: the existing `run_test.go` suite passes unchanged, with no edits to its expectations. A sequential
  run's `state.json` keeps the same fields.
- gitx: merge-tree returns the merged tree on a clean merge, and a conflicted tree plus file list on a conflict. The
  version check rejects git older than 2.40.
- Loop, with fake harnesses:
  - A three-phase group with `teams = 2` runs two lanes at once, then the third. It lands in design order, writes one
    checkpoint per phase, and the next phase starts from the combined tree.
  - The same design with `teams = 1` runs exactly as a design without the `Parallel:` lines.
  - A lane that hits max rounds halts the others after their current task, and the run stops. Resume finishes every lane
    and lands the group.
  - A crash between two landings resumes at the next lane, not at the start of the group.
  - A conflict starts an integration round. An approved fix lands, and repeated failure stops at `max_rounds`.
  - A combined verify failure starts an integration round.
  - Each lane's worker prompt marks its sibling phases off-limits.
  - `CommitPlans` on a landed group replays a linear history whose last tree matches the run worktree.
- End to end: add a two-lane group to the `e2e-smoke` change and run it with `teams = 2`. Watch two lane rows in
  `watch`, then `commit --merge`, and check that `git log` shows one commit per group phase.

## Risks

- **Shared files conflict often.** Registries, docs indexes, and `llms.txt` are touched by most phases. The integration
  turn handles these, but frequent conflicts cancel the speedup. Watch the integration round count in run logs. If it is
  high, regenerate known generated files, such as `docs/llms.txt`, after the merge instead of merging them.
- **Concurrent harness load.** Two workers plus their reviewers can hit provider rate limits. That shows up as harness
  errors that stop a lane. The default `teams = 1` keeps this opt-in.
- **Shared verify resources.** Verify commands that bind ports or write fixed temp paths can fail when lanes verify at
  the same time. A failure is visible as a flaky verify on one lane. Document that verify must be safe to run in
  parallel when `teams > 1`.
- **Lane refactor regressions.** Moving state out of `runner` touches most of the loop. The existing loop tests are the
  guard, and phase 2 changes no expectations.
- **Bad independence calls.** A group that is not really independent fails at landing, after all lanes have spent their
  turns. That cost is visible in the run log. The design skill tells planners to group only after the shared foundation
  has landed.
- **Data races.** Lanes share the runner. Run the orchestrate tests with `-race` in every phase from phase 4 on.

## TODO

### Phase 1: Parallel groups in the TODO grammar

- [x] Parse `Parallel: <name>` into `Phase.Group`, add `Todo.Groups()`, and add the three group rules to `Validate`,
  with parser and validation tests in `internal/change/todo_test.go`
- [x] Update `.agents/skills/design/SKILL.md` and `internal/templates/files/skills/design/SKILL.md`: replace "do not
      plan parallel work" with when and how to mark a group, and refresh the template golden tests
- [x] Docs: describe `Parallel:` lines and the group rules in `docs/concepts/change-lifecycle.md`

### Phase 2: Lane refactor

- [x] Move per-team state and the task, approve, handoff, worker, review, verify, and feedback methods from `runner`
      onto a `lane` in `internal/orchestrate/lane.go`. A sequential run uses one lane on the run worktree, and the
      existing loop tests pass unchanged
- [x] Docs: none (internal refactor with no behavior change)

### Phase 3: Git merge and lane worktrees

- [x] Add `MergeTrees(base, ours, theirs)` with a conflict file list, and a git version check, to `internal/gitx`, with
  tests for clean and conflicted merges
- [x] Let `EnsureWorktree` create a branch at a given commit for lane worktrees, and add a helper that removes
  `<slug>-p<n>` worktrees and branches, with tests
- [x] Docs: none (internal git helpers; behavior is documented in phase 4)

### Phase 4: Run groups in lanes

- [x] Add `implement.teams` to the config, defaults, profiles, and validation, with config tests
- [x] Add `GroupState` and `LaneState` to `Run`, with save and load tests
- [x] Run a group's phases in lanes up to `teams`: pick roles up front, create lane worktrees at `Group.Base`, add the
      sibling off-limits rule to the worker prompt, use per-lane agent and log names, halt lanes after a stop, and
      resume unfinished lanes, with loop tests run under `-race`
- [x] Land lanes in design order: untick, merge, re-tick, and write one checkpoint per phase. Run verify on the combined
  tree. A conflict or a failed verify stops the run for now. Add loop and `CommitPlans` tests for landing and for
  resume between landings
- [x] Docs: describe parallel groups, lanes, landing, and the verify-safety note in
  `docs/concepts/orchestrated-runs.md`, and `implement.teams` in `docs/reference/config.md`

### Phase 5: Integration rounds

- [x] Add the integration prompt template and the integration round (worker turn, verify, review, and an
  `integrate-<group>` checkpoint counted against `max_rounds`) for conflicts and combined verify failures, with loop
  tests for a fixed conflict, a fixed verify failure, and a stop at max rounds
- [x] Docs: describe integration rounds in `docs/concepts/orchestrated-runs.md`

### Phase 6: Status, watch, commit, and cleanup

- [x] Show lane positions and lane ticks in `status`, and one row per running lane in `watch` and the dashboard, with
  tests
- [x] Make `commit` refuse a run with lanes that have not landed, and make `done` remove lane worktrees and branches,
  with tests
- [x] Add a two-lane group to the `e2e-smoke` change design
- [x] Docs: update `docs/reference/commands.md` for `status`, `commit`, and `done`, and the "Stopping and observing"
  section of `docs/concepts/orchestrated-runs.md`
