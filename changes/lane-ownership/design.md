# Design: Let every lane own its tree, roles, and adapters

## Context

`internal/orchestrate` runs every phase step through a `lane` (`lane.go`). There are two kinds today:

- **The run lane** (`runner.seq`, returned by `r.lane()`). It runs sequential phases, and it also hosts integration
  rounds (`integrate.go`) and the final gate (`final.go`). It is built in `runner.prepare` (`run.go`) with only
  `worktree` and `changes` set, or lazily by `r.lane()` for tests that build a `runner` by hand. Its roles, adapters,
  Herdr runner, and cursor come from the runner.
- **A group lane**, built in `prepareLanes` (`group.go`). It carries its own `state *LaneState`, `groupIndex`,
  `worktree`, `changes`, `roles`, `worker`, `reviewers`, and `turns`, and runs its phase in `runPhase`.

`groupLane()` (`state != nil`) picks between the two in 16 places in `lane.go` and once in `plan.go`:

| Method | Run lane | Group lane |
| --- | --- | --- |
| `cur` | `&r.run.Cursor` | `&state.Cursor` |
| `taskBase`, `branchName` | `run.Base`, `run.Branch` | `run.Group.Base`, `state.Branch` |
| `restoreBranch` | `run.BranchHead`, else base | base |
| `save` | `r.save()` | `r.saveLane(l)` |
| `stop` | `r.stop` | set `LaneStopped`, save, `r.stop` |
| `materialize` | replay checkpoints as commits | nothing; landing commits |
| `lineup`, `workerAdapter`, `reviewerAdapters` | `r.roles`, `r.worker`, `r.reviewers` | own fields |
| `laneNumber` | 0 | `groupIndex + 1` |
| `agentRole`, `feedbackName`, `checkpointRef` | plain names | names with `p<phase>` |
| `siblings` | none | `siblingPhases` |
| `refreshPlan` | the body it was given | re-read the run lane's design |

Adapter setup exists twice: `runner.resolveAdapters`/`runner.wrapAdapter` (`run.go`) for the run lane and
`lane.resolveAdapters`/`lane.wrapAdapter` (`lane.go`) for group lanes. They differ only in agent names and report
labels.

Runner fields and who really needs them:

- `worktree`: the run tree. Run-level steps use it outside any lane: the group base snapshot and landing resets
  (`group.go`), the final snapshot (`final.go`), and worktree removal (`run.go`). It stays.
- `roles`: the run's chosen lineup, mirrored in `run.Roles`. Role selection (`applyRunRoles`, `applyRoles`,
  `selectRoles`), group lineup picks, `useLastGroupLineup`, `useFinalLineup`, and `landGroup` read and write it. Every
  write is followed by `r.resolveAdapters`. It moves into the run lane (see Approach).
- `changes`: the run tree's change store. Used by `implement.Validate` in `prepare`, `phaseHandoff` (`integrate.go`),
  and the summary (`summary.go`). The run lane holds the same store.
- `worker`, `reviewers`, `turns`: read only by the run lane's fallbacks and set only by `runner.resolveAdapters`.

Tests: `run_test.go` (package `orchestrate_test`) drives `orchestrate.Start` against a real temp git repo with
`fakeHarness`. `summary_test.go` and `usage_test.go` share that fake. The fake tells turns apart by prompt text: its
`Run` checks `# Review` and `# Final review` prefixes for reviewer turns and `# Finish phase` for handoffs, then pulls
file paths out of the prompt (`verdictPath`, `handoffPath`). Per-test `onWorker`/`onReviewer` hooks and helpers add
about 40 more checks, such as `# Task 1:`, `# Fix phase 1:`, `# Fix the final gate`, `# Integrate the parallel group`,
and `"\n## Phase 2:"`. `harness.Request.Role` is only `"worker"` or `"reviewer-N"`, so it cannot tell a task turn from a
handoff, a fix, an integration, or a final turn, and it carries no phase.

Constraints:

- `parallel-phases` ADR: a phase runs the same steps and prompts with or without a group. Group lanes keep their own
  worktree, branch, `p<phase>` names, and one landed checkpoint per phase. The sibling rule goes only to group lanes,
  not to `teams = 1` runs.
- `harness-adapters` ADR: extend `harness.Request`; do not add a second interface.
- `worktree-lifecycle` and `orchestrator` ADRs: the binary alone ticks boxes, writes checkpoints and commits, and owns
  the worktree. Nothing here changes that.
- `state.json` layout does not change. `Run` and `LaneState` keep their shared embedded `Cursor`.
- The run record can be replaced while a run is live, so the run lane must read `r.run` on each call, not cache pointers
  into it.

## Approach

### 1. Name each harness turn's step

Add one field to `harness.Request`:

```go
// Step says which orchestrated step a request serves. Adapters and runners
// ignore it; it lets a caller's fake tell turns apart without reading Prompt.
type Step struct {
	Kind   string // set by the orchestrator, for example "task" or "handoff"
	Phase  int
	Task   int    // the task number the prompt shows; 0 for phase-level steps
	Output string // the file the turn must write (verdict or handoff); "" if none
}
```

`internal/orchestrate` exports the kinds as constants: `StepTask`, `StepPhaseFix`, `StepIntegrate`, `StepHandoff`,
`StepFinalFix`, `StepTaskReview`, `StepPhaseReview`, `StepHandoffReview`, `StepFinalReview`. The `harness` package does
not know the vocabulary. `runWorker` and `workerAttempt` take a `harness.Step` from their callers (task attempt, phase
review fix, integration round, handoff, final fix) and set it on the request. `reviewerTurn` gains a `step` field that
`review`, `reviewHandoff`, the phase review, and `finalReview` fill, with `Output` set to the verdict path. The Herdr
runner forwards the request unchanged and keeps keying panes by `Role`.

The fake dispatches on `req.Role` (worker or reviewer) and `req.Step` (kind, phase, task), and writes its files to
`req.Step.Output`. `verdictPath`, `handoffPath`, and `isIntegrationPrompt` go away. Tests that check what a prompt says
as behavior keep that check, for example the sibling rule text in a group lane or the conflict text in an integration
prompt. Prompt wording stays covered by `prompt_templates_test.go`.

Rejected: keep a small prompt marker in the fake. It still couples every test to template wording, which is the problem.
Rejected: extend `Role` with a suffix such as `worker:handoff`. `Role` keys Herdr panes and saved sessions, so changing
its values changes behavior.

### 2. Build every lane with its own tree, roles, and adapters

Two constructors build lanes. Both set every owned field, so no lane method falls back to the runner.

```go
func newRunLane(r *runner, worktree *gitx.Worktree, changes *change.Store) *lane
func newGroupLane(r *runner, index int, state *LaneState, worktree *gitx.Worktree, roles Roles) (*lane, error)
```

`prepare` calls `newRunLane` right after `EnsureWorktree`. `prepareLanes` calls `newGroupLane`. `r.lane()` returns
`r.seq` and no longer builds a lane on first use; internal tests that need a lane call a constructor.

One `lane.useRoles(roles Roles) error` replaces both `resolveAdapters`/`wrapAdapter` pairs. It sets `l.roles`, starts
the lane's Herdr runner on its own worktree on first use, and builds and wraps the worker and reviewer adapters. A group
lane's constructor calls it with the phase's lineup. The run lane gets it at every place that today calls
`r.resolveAdapters`: after `applyRunRoles` in `prepare`, and in `applyRoles`, `useLastGroupLineup`, `useFinalLineup`,
and `landGroup`. Each becomes `r.lane().useRoles(r.roles)`.

### 3. The run lane owns the run's lineup

`runner.roles` goes away. The run lane's `l.roles` is the only copy of the run's current lineup, and `run.Roles` stays
its saved form. Every place that writes `r.roles` today calls `r.lane().useRoles(roles)` instead, so choosing a lineup
and building its adapters are one step that cannot drift apart:

- the resume branch of `applyRunRoles`, which after `resume-plan` takes the plan's roles;
- the new-run path in `applyRunRoles`, `applyRoles`, and `selectRoles` (`run.go`);
- `useLastGroupLineup` and `landGroup` (`group.go`), `useFinalLineup` (`final.go`), and the integration lineup switch
  (`integrate.go`).

`useRoles` returns early when the new lineup has the same agents as the current one, so callers drop their own
`Equal`/`sameAgents` guards. Reads of `r.roles.MaxRounds` (group lineups in `group.go`, integration, the final lineup)
read `r.lane().maxRounds()`. Reads of the whole lineup read `r.lane().lineup()`.

This lands after `resume-plan`. That change puts resume role selection behind one plan and one branch of
`applyRunRoles`, which leaves a short, fixed list of writers to convert.

Lane accessors read their own fields: `lineup()` returns `l.roles`, `maxRounds()` returns `l.roles.MaxRounds` (group
lineups already carry the run's budget), and `workerAdapter()`/`reviewerAdapters()` return `l.worker`/`l.reviewers`.

The parts of a lane's identity that come from being in a group become data set by the constructor:

```go
// laneScope names a lane among the others in its run.
type laneScope struct {
	number   int    // 1-based row in Run.Group.Lanes; 0 for the run lane
	tag      string // "p<phase>" for a group lane; "" for the run lane
	parallel bool   // sibling phases run beside this lane
}
```

`laneNumber` returns `scope.number`. `agentRole`, `feedbackName`, `checkpointRef`, and the `phase N` report labels join
`scope.tag` when it is set, so the run lane's names stay `worker`, `feedback.md`, and `refs/good-vibes/<slug>/<name>`,
and a group lane's stay `worker-p3`, `feedback-p3.md`, and `refs/good-vibes/<slug>/p3/<name>`. `siblings` returns phases
only when `scope.parallel` is set, which keeps the `teams = 1` rule from the ADR.

Runner fields deleted: `worker`, `reviewers`, `turns`, and `changes`. `prepare`, `phaseHandoff`, and the summary read
`r.lane().changes`. Runner methods deleted: `resolveAdapters`, `wrapAdapter`.

### 4. Keep the one real difference behind a progress seam

Where a lane keeps its progress is the one thing that truly differs. There are two real stores, the run record and a
lane record in `Run.Group.Lanes`, so a small interface with two implementations is a real seam, not a guess.

```go
// laneProgress is where a lane keeps its position and checkpoints.
type laneProgress interface {
	cursor() *Cursor
	branch() string
	base() string            // commit the lane branched from
	head() string            // commit the branch should point at now
	setStatus(LaneStatus)    // lane record only; the run record ignores it
	save() error
	commit() error           // turn approved checkpoints into commits, or leave them to landing
}
```

- `runProgress{r}` reads `r.run` on every call. `head` is `run.BranchHead`, else `run.Base`. `save` is `r.save()`.
  `commit` is today's `lane.materialize` body, moved to `r.materialize()`, because it replays run checkpoints on the run
  tree. `final.go`, `group.go`, and `summary.go` call `r.materialize()` directly.
- `groupProgress{r, index, state}` holds the lane's `LaneState`. `base` and `head` are `run.Group.Base`. `save` copies
  the state into `Run.Group.Lanes[index]` under `r.mu`, which is today's `saveLane` taking an index and a state.
  `commit` does nothing.

Lane methods use the seam: `cur` → `progress.cursor()`, `taskBase` → `base()`, `branchName` → `branch()`,
`restoreBranch` → `head()`, `save` → `progress.save()`, the approve path → `progress.commit()`, and `stop` →
`setStatus(LaneStopped)`, `save()`, then `r.stop`. `runPhase` reads its phase from `l.cur().Phase` and calls
`setStatus(LaneDone)` and `setStatus(LaneStopped)`. `lane.refreshPlan` always re-reads the run lane's design; both
callers pass a body that was just read or written from that same file, so the plan is the same.

`groupLane()`, `lane.state`, and `lane.groupIndex` are deleted.

Rejected: a lane interface with sequential and group implementations. The two share almost every step and would copy
them (proposal). Rejected: a `func() error` save field plus a cursor pointer. Base, branch, head, status, and commits
all follow the same store, so they belong in one place; separate fields would leak the store choice across the lane.

## Verification

- `go test ./...` and `golangci-lint run` stay green after each phase.
- Phases 2 and 3 change no test assertion in `run_test.go`, `summary_test.go`, or `usage_test.go`. Only the internal
  tests that build lanes by hand (`run_internal_test.go`, `review_test.go`) change, to use the constructors. The
  existing suite covers the behavior that must not move:
  - a sequential run, task and phase review cadences, resume after a block and after a stop;
  - a parallel group with `teams = 2`, landing in design order, a merge conflict integration, and a combined verify
    integration;
  - a group run with `teams = 1`, which must not show siblings in the worker prompt;
  - the final gate's fix and review rounds and its lineup switch;
  - lane events carrying lane numbers, per-phase feedback names, refs, and Herdr agent names.
- After phase 1, change a heading in a prompt template, such as `# Finish phase`, and run the package tests. Only
  `prompt_templates_test.go` fails. Revert.
- After phase 1, `rg 'HasPrefix\((req|request)\.Prompt|verdictPath|handoffPath' internal/orchestrate` finds nothing.
- After phase 3, `rg 'r\.roles\b|r\.resolveAdapters' internal/orchestrate` finds nothing.
- After phase 4, `rg 'groupLane|l\.state\b|groupIndex|r\.worker\b|r\.reviewers\b|r\.turns\b' internal/orchestrate` finds
  nothing.
- After phase 4, run the `e2e-smoke` change with a real harness and `implement.teams = 2`. `state.json`, the lane
  branches, the refs under `refs/good-vibes/<slug>/`, and the Herdr pane names match a run on `main`.

## Risks

- **Lineup before the run lane exists.** Role selection runs in `prepare` before or after `newRunLane`. The run lane
  must be built before the first `useRoles` call, or the lineup has nowhere to live. `prepare` builds the run lane right
  after `EnsureWorktree`, before `applyRunRoles`. Resume and new-run tests cover both orders.
- **Lost equality guards.** Callers today skip adapter rebuilds when the lineup is unchanged, which keeps saved
  sessions. `useRoles` takes over that guard. A bug there clears sessions on every phase boundary; the session resume
  tests catch it.
- **Name drift.** A wrong `scope.tag` join renames Herdr agents, feedback files, or refs. A renamed agent loses its
  saved session on resume; a renamed ref hides checkpoints. Existing tests assert these names, and the e2e check
  compares them.
- **Stale run record.** If `runProgress` caches `&r.run.Cursor`, a replaced run record goes stale. It must read `r.run`
  on each call, as `cur` does now. Resume tests replace the record.
- **Step drift.** A call site that sets the wrong `Step.Kind` makes the fake answer the wrong turn. Tests fail loudly,
  since the fake writes no verdict or handoff for an unknown step. Real adapters ignore `Step`, so production behavior
  does not depend on it.
- **Overlap with other changes.** `resume-plan` rewrites role and resume code in `run.go` (`applyRunRoles`,
  `savedRoles`). Land it first; Phase 3 here then converts the writers it leaves. `usage-rollup` changes `laneTotals` in
  `group.go` and `task_totals.go`; this change touches `prepareLanes`, `runPhase`, and `saveLane` in `group.go` but not
  `laneTotals`. Whichever lands second rebases; conflicts should be small and local.

## TODO

### Phase 1: Dispatch the test fake by role and step

- [ ] Add `harness.Step` to `harness.Request` and the `Step*` kind constants in `internal/orchestrate`; set the step on
      every worker turn (task, phase fix, integration, handoff, final fix) and reviewer turn (task, phase, handoff,
      final review), with `Output` set to the verdict or handoff path. Switch `fakeHarness.Run` to dispatch on `Role`
      and `Step` and write to `Step.Output`, delete `verdictPath`, `handoffPath`, and `isIntegrationPrompt`, and convert
      the per-test `onWorker`/`onReviewer` hooks in `run_test.go`, `summary_test.go`, and `usage_test.go` from prompt
      headings to `Step` checks, keeping only checks that assert prompt content as behavior. Add a test that each step
      kind reaches the fake with the right phase, task, and output.

### Phase 2: Give every lane its own roles and adapters

- [ ] Build the run lane with `newRunLane` and group lanes with `newGroupLane`, and replace both `resolveAdapters` and
      `wrapAdapter` pairs with `lane.useRoles`, called by the group lane constructor and at each run-level lineup
      switch. Make `lineup`, `maxRounds`, `workerAdapter`, and `reviewerAdapters` read lane fields, route `prepare`,
      `phaseHandoff`, and the summary through `r.lane().changes`, and delete `runner.worker`, `runner.reviewers`,
      `runner.turns`, and `runner.changes`. Update the internal tests that build lanes by hand to use the constructors.

### Phase 3: Let the run lane own the run's lineup

- [ ] Delete `runner.roles`. Convert every writer (`applyRunRoles`, `applyRoles`, `selectRoles`, `useLastGroupLineup`,
      `landGroup`, `useFinalLineup`, and the integration lineup switch) to `r.lane().useRoles`, move the same-agents
      guard into `useRoles`, and read the round budget and lineup through `r.lane()`. Build the run lane before the
      first lineup choice in `prepare`. Keep the resume, roster, final gate, and session tests green, and add a test
      that an unchanged lineup at a phase boundary keeps saved sessions.

### Phase 4: Save lane progress through one seam

- [ ] Add `laneProgress` with `runProgress` and `groupProgress`, and `laneScope` set by the constructors. Route `cur`,
      `taskBase`, `branchName`, `restoreBranch`, `save`, `stop`, the approve commit, `runPhase` status, names, siblings,
      and `refreshPlan` through them; move the commit replay to `r.materialize()`; and delete `groupLane()`,
      `lane.state`, and `lane.groupIndex`. Re-check `docs/concepts/orchestrated-runs.md` against the new code and bump
      its `last_verified`, then run `good-vibes docs lint`.
