# Design: One operation writes a run's checkpoints to its branch

## Context

Five paths turn checkpoints into commits on a run branch. Each builds `CommitPlans`, calls `gitx` `Replay`, and updates
the run by hand:

| Caller | Where | Worktree | Sets `CommitPer` | Sets `BranchHead` | Saves |
| --- | --- | --- | --- | --- | --- |
| Run loop (task, group landing, final gate, summary, auto-close) | `runner.materialize` in `internal/orchestrate/progress.go` | keeps it | yes, always `task` | yes | caller saves later through `runner.save` (run lock) |
| `commit`, `sign` | `replayRun` in `internal/cli/commit.go` | removes it when done, `--merge`, or `--checkout` | yes | no | `Store.Save` |
| Landing screen `s` | `landSession.sign` in `internal/cli/land.go` | removes it | yes | no | `Store.Save` |
| Landing screen `p` | `landSession.cycle` in `internal/cli/land.go` | removes it | yes | no | `Store.Save` |
| Landing replay, `pr` | `replayForLanding` in `internal/cli/land.go` | removes it | yes | no | `Store.Save` |

The worktree guard, `removeWorktreeForReplay`, sits in `internal/cli/commit.go`. It refuses when the worktree's tree
differs from the last checkpoint's tree, then removes the worktree.

`runProgress.head()` returns `Run.BranchHead`, or `Run.Base` when that is empty. After every worker turn,
`lane.restoreBranch` resets the branch to that head with `reset --mixed`. `Replay` runs `update-ref` on the branch even
while a live worktree has it checked out, so a CLI replay of a stopped run moves the branch under the worktree. The run
record still names the old head, and the first turn after a resume rewinds the branch.

```mermaid
sequenceDiagram
  participant P as person
  participant CLI as commit / sign
  participant G as git
  participant L as lane (resume)
  P->>CLI: good-vibes commit slug --per squash (run stopped)
  CLI->>G: update-ref branch -> squash commit
  CLI->>CLI: save CommitPer=squash, BranchHead unchanged
  P->>L: good-vibes implement slug --run id
  L->>L: worker turn
  L->>G: HEAD is squash commit, expected BranchHead or Base
  L->>G: reset --mixed old head (replay lost)
```

Constraints:

- Group lanes leave commits to landing. `groupProgress.commit` stays a no-op.
- The run loop must save under `runner.mu` and emit `EventState`. Auto-close trims a checkpoint and rolls back when the
  replay fails, so the run loop needs a replay that does not save.
- `cli` parses flags, prints, and calls one package. Mode gates (`implement.commit`, run status, `Run.Group`) are caller
  policy; `run-policy` may move them later.

## Approach

### The operation

One module in `internal/orchestrate`, a new `materialize.go`, owns grouping, signing, plans, the worktree guard, the
replay, and the run fields. It has two entry points: a core the run loop calls inside its own save path, and a `Store`
method that guards the worktree and saves, for every caller outside the loop.

```go
// MaterializeOptions says how a run's checkpoints become commits.
type MaterializeOptions struct {
    // Per is the grouping: PerTask, PerPhase, or PerSquash.
    // "" keeps Run.CommitPer, then PerTask.
    Per string
    // Sign signs every commit.
    Sign bool
    // RemoveWorktree removes Run.Worktree before the replay. It refuses
    // when the worktree holds edits the last checkpoint does not.
    // Store.Materialize only.
    RemoveWorktree bool
}

// Materialized is what the replay wrote.
type Materialized struct {
    Head    string // new branch tip, also saved as Run.BranchHead
    Per     string // grouping used, also saved as Run.CommitPer
    Commits int    // number of commits on top of Run.Base
}

// Replayer writes commits to a branch. *gitx.Repo and *gitx.Worktree satisfy it.
type Replayer interface {
    Replay(branch, base string, plans []gitx.CommitPlan, sign bool) (string, error)
}

// Materialize replays run's checkpoints onto run.Branch from run.Base and sets
// Run.CommitPer and Run.BranchHead. It never saves or touches a worktree.
func Materialize(repo Replayer, run *Run, opts MaterializeOptions) (Materialized, error)

// Materialize guards and removes the worktree when asked, calls Materialize,
// and saves run. On any error the run record is not saved.
func (s *Store) Materialize(repo *gitx.Repo, run *Run, opts MaterializeOptions) (Materialized, error)
```

`Store.Materialize` with `RemoveWorktree: false` on a run whose worktree exists replays in place. That is the stopped-run
`commit` and `sign` path, and the `BranchHead` it saves is what a resume needs.

`BranchHead` is set on every replay, also when the worktree is removed. A finished run never reads it, and a stale value
is the bug this change fixes.

### Callers after the change

```mermaid
flowchart TD
  subgraph orchestrate
    CORE[Materialize: plans, replay, CommitPer, BranchHead]:::new
    STORE[Store.Materialize: worktree guard, core, save]:::new
    LOOP[runner.materialize: implement.commit gate] --> CORE
    STORE --> CORE
  end
  subgraph cli
    COMMIT[replayRun: commit, sign] --> STORE
    SIGN[landSession.sign] --> STORE
    CYCLE[landSession.cycle] --> STORE
    LAND[replayForLanding, pr] --> STORE
  end
  CLOSE[close-step: close commit] -.-> CORE
  BATCH[land-batch] -.-> STORE
  classDef new stroke-width:3px
```

- `runner.materialize` keeps its `implement.commit` gate and calls `Materialize(r.worktree, r.run, {Per: PerTask, Sign:
  mode == sign})`. Behavior is unchanged: a resumed run writes one commit per task, as `implement.commit` documents.
- `replayRun` keeps its status, group, gate-warning, and checkpoint checks, then calls `Store.Materialize` with
  `RemoveWorktree: run.Status == Done || merge || checkout`.
- `landSession.sign` and `landSession.cycle` call `Store.Materialize` with `RemoveWorktree: true`. `cycle` passes
  `Sign: s.signed`. The screen still owns `s.signed`.
- `replayForLanding` keeps its skip rules and calls `Store.Materialize` with `RemoveWorktree: true` and `Per: ""`.
- `removeWorktreeForReplay` moves into the module and is no longer exported from `cli`. Its error text stays the same,
  so `TestCommitRefusesUncheckpointedWorktreeEdits` keeps passing.
- Every caller prints the same lines as today from `Materialized.Head`, `Per`, and `Commits`.

`close-step` calls `Materialize` from inside the run loop for its close commit. `land-batch` calls `Store.Materialize`.
When `land-batch` needs another base, it adds an `Onto` field to `MaterializeOptions`. This change does not add it.

### Rejected options

- **Set `BranchHead` in each CLI copy.** It fixes the bug, and the next copy drifts again.
- **Let `restoreBranch` accept any head the checkpoints could produce.** It weakens the guard against a worker that
  commits on its own.
- **One entry point that always saves.** The run loop saves under its lock and rolls back auto-close before saving, so a
  saving core would double-save or save a state it is about to undo.

## Verification

- `go test ./...` and `golangci-lint run` stay green.
- **The bug.** An orchestrate test runs a change with two tasks under `implement.commit = "checkpoint"`, stops after
  task 1 with the worktree kept, calls `Store.Materialize` with `Per: PerSquash`, resumes, and finishes task 2. Before
  the fix the branch log after the resume lacks the squash commit and the run reports "the worker moved branch". After
  the fix the squash commit is an ancestor of the branch tip and no such warning appears. The same test with `Sign` on
  a test signing key, or with `unsigned` mode and `Per: PerPhase`, covers `sign` and real-commit runs.
- **CLI end to end.** A `commit` test on a stopped run checks that the saved `BranchHead` equals `git rev-parse` of the
  branch. The existing `commit`, `sign`, landing, and `pr` tests keep their output assertions unchanged.
- **The module.** Table tests on `Materialize` and `Store.Materialize` cover: empty `Per` falls back to `CommitPer`, then
  task; each grouping's commit count; repeating a replay keeps the head; uncheckpointed edits refuse and leave the
  worktree and the saved run alone; a missing worktree with `RemoveWorktree` is fine; a replay error leaves `CommitPer`
  and `BranchHead` unchanged.
- **The run loop.** Existing `unsigned` and `sign` run tests and `autoclose_test` keep passing, including the
  `BranchHead` assertion and the auto-close rollback when the replay fails.

## Risks

- **A caller loses its worktree rule.** `commit` keeps the worktree of a stopped run; landing removes it. Passing the
  wrong `RemoveWorktree` deletes a worktree a resume needs, or leaves one that locks the branch. The CLI tests for
  `commit` on stopped and finished runs and for landing catch both.
- **The core mutates on failure.** If `Materialize` sets fields before `Replay` succeeds, a failed replay leaves a
  record that disagrees with git. The module tests assert that a failed replay changes nothing.
- **Double save under the run loop.** If the run loop called `Store.Materialize`, it would save outside `runner.mu`
  and race the check updates. The run loop only calls the core; review checks this.
- **Output drift.** Moving the print data into `Materialized` could change a count. Output assertions in the CLI tests
  catch it.

## TODO

### Phase 1: One replay operation, and commit and sign keep their history across a resume

Complexity: high (reasons about branch state under a live worktree, the resume reset, and the run lock in one slice)
Risk: high (rewrites run branches and the saved run record; the bug only shows across a stop and resume)

- [x] Add `Materialize`, `Store.Materialize`, `MaterializeOptions`, `Materialized`, and `Replayer` in
      `internal/orchestrate`, with the worktree guard moved in from `cli`. Switch `replayRun` (`commit`, `sign`) to
      `Store.Materialize`. Land the resume test that fails on today's code (stopped run, replay with a new grouping,
      resume, the replayed commit survives) with the module's table tests and a CLI test that the saved `BranchHead`
      matches the branch tip.
- [x] Docs: say in `docs/reference/commands.md` (`commit`, `sign`) that a replay of a stopped run survives a resume, and
      add `Materialize` to `GLOSSARY.md` as the one operation that writes a run's checkpoints to its branch. Keep
      `docs/concepts/orchestrated-runs.md` within its line budget.

### Phase 2: The landing screen and landing replay use the operation

Parallel: callers
Complexity: medium (follows the Phase 1 pattern across three call sites, each with its own worktree and signing rule)
Risk: medium (landing and `pr` replay finished runs; CLI landing tests cover output and worktree removal)

- [x] Switch `landSession.sign`, `landSession.cycle`, and `replayForLanding` to `Store.Materialize` with
      `RemoveWorktree: true`, and delete their copies of plans, replay, and field updates. Keep every printed line, and
      extend the landing tests to assert the saved `BranchHead`.

### Phase 3: The run loop uses the operation

Parallel: callers
Complexity: medium (one call site, but it sits inside the run lock, group landing, and auto-close rollback)
Risk: medium (every `unsigned` and `sign` run commits through it; run and auto-close tests cover it)

- [x] Make `runner.materialize` keep only its `implement.commit` gate and call `Materialize` on the run worktree with
      `Per: PerTask`. Keep the auto-close rollback and the group landing call working, with a test that a failed replay
      leaves `BranchHead` and `CommitPer` unchanged.

## Reviews

- [x] Final review: claude@claude-opus-5-5
