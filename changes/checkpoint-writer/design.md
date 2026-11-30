# Design: One Checkpoint writer

## Context

All checkpoint writes live in `internal/orchestrate`. Nine functions write one, in two families.

**Lane writers** run on any lane and use the lane's own seams: the lane recorder for the step and usage window, the
lane's `progressSink` cursor for the record, and `laneBranch.commit()` to commit (the run lane materializes; a group
lane's `commit` is a no-op and leaves commits to landing).

| Writer | File | Mode | Ref | Note | Step | Usage | Forecast | Commit |
|---|---|---|---|---|---|---|---|---|
| `approve` | `lane.go` | append | `l.checkpointRef("task-<n>")` | `taskNotePath` | `l.setStep("")` | `closeWindow()` | yes | `store.commit()` |
| `checkpointPhaseFix` | `lane.go` | append | `l.checkpointRef("phase-<n>-review-<round>")` | `phaseFixNotePath` | `l.setStep("")` | `closeWindow()` | yes | `store.commit()` |
| `checkpointHandoff` | `lane.go` | replace last, same phase only | `last.Ref` | none | `l.setStep("")` | kept | **no** | `store.commit()` |

**Runner writers** always run on the run lane, write `r.run` directly, and build refs by hand.

| Writer | File | Mode | Ref | Note | Step | Usage | Forecast | Commit |
|---|---|---|---|---|---|---|---|---|
| `saveCheckpoint` (landing) | `group.go` | append | `refs/good-vibes/<slug>/phase-<n>` | `laneCommitSummary` | `r.run.Step = ""` | given | yes | none; group end |
| `saveCheckpoint` (integration) | `integrate.go` | append | `.../integrate-<group>[-k]` | `integrateNotePath(group)` | `r.run.Step = ""` | given | yes | none; group end |
| `saveSyncCheckpoint` | `sync.go` | append | `.../sync-<short target>` | `integrateNotePath(sync)` | `r.run.Step = ""` | given | **no** | none; `finishSync` |
| `saveFinalCheckpoint` | `final.go` | append, `Final` | `.../final` | `finalFixNotePath` | `r.run.Step = ""` | given | yes | `r.materialize()` |
| `recordClose` | `autoclose.go` | append, `Close` | `.../close` | `closing.Result` | **not cleared** | none | yes | `materialize`, drop record on error |
| `foldSummary` | `summary.go` | replace last | `last.Ref` | none | **not cleared** | kept | **no** | `r.materialize()` |

Facts the design leans on:

- `r.lane()` is the run lane, and the run lane's cursor is `r.run`, so `r.run.Checkpoints` and
  `r.lane().cur().Checkpoints` are the same slice. `r.materialize()` is what the run lane's `store.commit()` calls.
- `refreshForecast` takes `r.mu`. Every current caller therefore runs without `r.mu` held, so the module can clear the
  step through `recorder.Update`, which also takes `r.mu`, without a new deadlock.
- In `finishSync`, `saveSyncCheckpoint` runs before `r.run.Base = target`, then the caller sets `r.run.Forecast = nil`
  and materializes. A forecast computed inside the writer would compare against the old base.
- Landing and integration checkpoints are materialized once, by `group.go` after `integrateCombinedTree`, not one by
  one.
- Close-out usage is saved as `run.Closeout.Usage` and rolled up in `rollup.go`; a handoff's review spend is folded into
  the phase's last checkpoint by `foldPhaseUsage`. Neither belongs in a new usage value on the checkpoint.
- During close-out, `callHarness` saves `Step = closeout`. `recordClose` and the post-close-out `foldSummary` leave it,
  so the record saved after the close still says `closeout` until `finish` clears it.

```mermaid
flowchart TD
  subgraph lane writers
    AP[approve] & PF[checkpointPhaseFix] & HO[checkpointHandoff]
  end
  subgraph runner writers
    LD[saveCheckpoint: landing] & IN[saveIntegrationCheckpoint] & SY[saveSyncCheckpoint]
    FI[saveFinalCheckpoint] & CL[recordClose] & SU[foldSummary]
  end
  AP & PF & HO -->|setStep, closeWindow| REC[lane recorder]
  AP & PF & HO --> SNAP[worktree.Snapshot]
  LD & IN & SY & FI & CL & SU --> SNAP
  LD & IN & SY & FI & CL & SU -->|r.run.Step = '' or nothing| RUN[(r.run)]
  AP & PF & HO & LD & IN & FI & CL --> FC[refreshForecast]
  AP & PF & HO -->|store.commit| MAT[materialize]
  FI & CL & SU --> MAT
```

## Approach

### The module

One new file, `internal/orchestrate/checkpoint.go`, holds the Checkpoint module. Its interface is one method on the lane
and one request type. Callers say what happened; the module decides how it is recorded.

```go
// checkpointKind names why a checkpoint is written.
type checkpointKind string

const (
	kindTask        checkpointKind = "task"
	kindPhaseFix    checkpointKind = "phase-fix"
	kindHandoff     checkpointKind = "handoff"
	kindLanding     checkpointKind = "landing"
	kindIntegration checkpointKind = "integration"
	kindSync        checkpointKind = "sync"
	kindFinal       checkpointKind = "final"
	kindClose       checkpointKind = "close"
	kindSummary     checkpointKind = "summary"
)

// checkpointWrite is what the caller knows. The module derives the rest.
type checkpointWrite struct {
	Kind    checkpointKind
	Phase   change.Phase  // task, phase fix, handoff, landing, integration
	Todo    *change.Todo  // landing and integration last task; sync, final, close phase
	Task    int           // task: the global task number
	Text    string        // task: the task text; close: the subject
	Subject string        // landing and close: commit text the caller already has
	Body    string
	Usage   Usage         // landing, integration, sync, final: the round's usage
	Group   string        // integration
	Target  string        // sync: the new base commit
}

// checkpoint writes one checkpoint and returns the record it saved. A replace
// kind with nothing to replace returns the zero Checkpoint and no error.
func (l *lane) checkpoint(w checkpointWrite) (Checkpoint, error)
```

Behind that interface, a `kindRules` table holds every difference between kinds, each with a comment naming its reason.
The module code reads the rule; no caller branches on step, usage, forecast, or commit.

```go
type kindRule struct {
	replace  bool        // re-snapshot the last checkpoint instead of appending
	usage    usageSource // usageWindow, usageGiven, usageNone
	forecast bool        // refresh after the write
	commit   bool        // call laneBranch.commit after the write
	rollback bool        // drop the appended record when commit fails
	final    bool        // set Checkpoint.Final
	close    bool        // set Checkpoint.Close
}
```

| Kind | Name and ref | Message | Commit text | Usage | Forecast | Commit |
|---|---|---|---|---|---|---|
| task | `task-<n>` | task text | task note | window | yes | yes |
| phase fix | `phase-<n>-review-<round>` | `Fix phase n review findings: …` | phase fix note | window | yes | yes |
| handoff | last, same phase only | last | last | kept | yes | yes |
| landing | `phase-<n>` | `Phase n: …` | given | given | yes | no: group end |
| integration | `integrate-<group>[-k]` | `Integrate group "…"` | integrate note | given | yes | no: group end |
| sync | name `sync`, ref `sync-<short target>` | `Sync with … at …` | sync note | given | no: caller clears | no: `finishSync` |
| final | `final`, `Final` | `Final gate fixes` | final fix note | given | yes | yes |
| close | `close`, `Close` | subject | given | none | yes | yes, rollback |
| summary | last | last | last | kept | yes | yes |

The module owns:

- **Ref naming.** `checkpointRef` moves into the module unchanged, so a group lane still puts its refs under its phase
  tag. The sync suffix and `integrationCheckpointName` move in beside it. No caller formats `refs/good-vibes/...`.
- **Commit note.** The module reads the kind's note path with `l.readNote` and `change.ParseCommitNote`. Landing and
  close pass `Subject` and `Body`, because their text comes from `laneCommitSummary` and `closing.Result`.
- **Phase filing.** Sync and final file under `lastPhaseWithTasks(Todo)`; close uses `closeCheckpointPhase`. Landing and
  integration set `Task` to the phase's last global task, as `saveCheckpoint` does now.
- **Step.** Always cleared through `l.setStep("")` after the snapshot succeeds, so every kind writes the step under the
  run lock the recorder already uses.
- **Usage source.** `window` closes the lane recorder's window; `given` takes `w.Usage`; `none` writes zero for an
  append and keeps the old value for a replace.
- **Forecast and commit.** `l.r.refreshForecast(tree)`, then `l.store.commit()` when the rule says so. On the run lane
  that is `r.materialize()`, the call final, close, and summary make today.

```mermaid
sequenceDiagram
  participant C as caller
  participant M as lane.checkpoint
  participant W as worktree
  participant R as lane recorder
  participant F as refreshForecast
  participant B as laneBranch.commit
  C->>M: checkpointWrite{kind, phase, facts}
  M->>M: rule := kindRules[kind]; name, ref, message, note
  alt replace and no matching last checkpoint
    M-->>C: zero Checkpoint, nil
  end
  M->>W: Snapshot(ref, message)
  W-->>M: ref, commit, tree
  M->>R: setStep("")
  opt usage = window
    M->>R: CloseWindow()
  end
  M->>M: append record, or rewrite last.Commit and last.Tree
  opt rule.forecast
    M->>F: refresh(tree)
  end
  opt rule.commit
    M->>B: commit()
    alt commit fails and rule.rollback
      M->>M: drop the appended record
    end
  end
  M-->>C: Checkpoint, err
```

Callers keep what is theirs: `approve` still ticks the design, clears reviewer sessions, saves, reports, and emits
`EventApproved`; `finishSync` still moves `base`, clears the forecast, and materializes; `autoClose` still runs inside
`Plan.Apply`. `saveCheckpoint`, `saveSyncCheckpoint`, `saveFinalCheckpoint`, `recordClose`'s body,
`checkpointPhaseFix`'s body, `checkpointHandoff`'s body, and `foldSummary`'s body collapse into one call each.
`saveCheckpoint` is deleted.

### Drift rulings

| Drift | Ruling | Why |
|---|---|---|
| Sync never refreshes the forecast | **Intended; keep** | The writer runs before `base` moves, so a forecast there compares against the old base. `finishSync` clears the forecast after the move, which is the right answer: the run now sits on the tip. The rule says `forecast: no`, with this reason. |
| Close never clears the step | **Bug; fix** | The record saved after the close still says `closeout`, and the feed shows it until `finish`. The module clears it for every kind. |
| Summary re-snapshot never clears the step | **Bug; fix** | Same cause after the close-out turn; the same uniform clear fixes it. |
| Handoff and summary re-snapshots skip the forecast | **Bug; fix** | The forecast is "the newest checkpoint tree against the base tip". A re-snapshot makes a new newest tree, so the saved forecast describes a tree that is gone. One local merge per phase is cheap. |
| Final materializes, integration and landing do not | **Intended; keep** | Group lanes land one after another, then `group.go` materializes once after the combined verify. Replay is idempotent, so a stop in between loses nothing. Sync must defer because the replay base moves after the write. |
| Lane writers use `setStep` and `closeWindow`; runner writers set `r.run.Step` and take totals | **Step: unify. Usage: intended** | The step write is the same fact and now goes through the recorder for every kind. The usage source differs on purpose: a lane task owns an open window; a runner round sums usage from its own turns or landed lanes; close and the re-snapshots record their spend elsewhere (`Closeout.Usage`, `foldPhaseUsage`). The table names the source per kind. |
| Close drops its record when materialize fails | **Intended; keep** | `Plan.Apply` resets the worktree on error, so a kept record would point at a tree the worktree no longer has. Other kinds keep their record, because their tree stays. |

### Rejected options

- **A shared helper function.** It removes copied lines but leaves each caller choosing step, usage, forecast, and
  commit, which is where every drift started. Shallow: the interface would be as wide as the code it hides.
- **The module on the runner.** Group lanes would reach back to the runner for their ref tag and usage window, which the
  lane already owns. The runner reaches the run lane in one call, so the lane is the cheaper home.
- **One method per kind.** Nine methods are nine small seams; the kind table would spread back across them.
- **An exported type.** Nothing outside `orchestrate` writes checkpoints; the module stays unexported.

## Verification

- **Table test per kind** in `internal/orchestrate/checkpoint_internal_test.go`, built on a lane over a temp git repo
  like `newRoundProgressLane` in `round_test.go`. Each row sets up the cursor, writes one checkpoint, and asserts: the
  ref exists and points at the returned commit; the record's name, ref, phase, task, `Final`, `Close`, message, subject,
  and body; `Step` is empty; usage equals the window, the given value, zero, or the kept value as the rule says; the
  forecast was refreshed or left as it was; and a stub `laneBranch` saw `commit` called or not.
- **Group lane row.** A task on a group lane writes its ref under the lane's tag, and `commit` is the no-op.
- **Replace rows.** Handoff on a different phase and summary with no checkpoints write nothing and return no error.
- **Failure rows.** A snapshot error leaves the record and step untouched. A close whose commit fails drops its record;
  a task whose commit fails keeps it.
- **Sync row.** The forecast is untouched and no commit runs; the existing `sync_test.go` cases still show `forecast`
  cleared and the branch replayed from the new base.
- **Bug fixes first.** Before the move, add a failing test that the record saved after auto-close has an empty step, and
  one that a handoff re-snapshot refreshes the forecast.
- **End to end.** The existing run, group, integration, sync, final gate, commit plan, materialize, and auto-close tests
  pass unchanged: same refs, same commit messages, same replayed history.
- `make test`, `make lint`, `good-vibes docs lint`.

## Risks

- **A replay loses work.** If a rule commits too early (sync before `base` moves) or a ref name changes, replay writes
  the wrong history. Caught by `sync_test.go`, `materialize_*_test.go`, and the commit plan tests, which assert refs and
  commit trees.
- **Lock order.** The step clear now takes `r.mu` for runner kinds. A caller that holds `r.mu` would deadlock, but so
  would `refreshForecast` today. The race detector run of the group tests would show a new problem.
- **Usage double count.** Using the window for a runner kind would count a round twice in the rollup. The table test
  pins each kind's source, and `rollup_test.go` checks totals.
- **Close rollback.** If rollback ran for other kinds, an approved task would lose its record while its design box stays
  ticked. The failure rows pin rollback to close.
- **Extra forecast cost.** Two more local merges per phase. They read local refs only and write no worktree.

## TODO

### Phase 1: The Checkpoint module, with the lane's writers

Complexity: medium (a new seam over the recorder, worktree, and commit sink, holding the lock rule and the group-lane
ref rule)

Risk: medium (task and phase fix checkpoints feed every replay, but the run, group, and commit plan tests pin refs and
history)

- [x] Add the Checkpoint module in `internal/orchestrate/checkpoint.go`: `checkpointKind`, `checkpointWrite`, the
      `kindRules` table with a reason per rule, and `lane.checkpoint`, with `checkpointRef` moved in. Move `approve` and
      `checkpointPhaseFix` onto it, and add the table test rows for task (run lane and group lane) and phase fix,
      including the snapshot failure row.
- [x] Move `checkpointHandoff` onto the module as the handoff kind. First add a failing test that a handoff re-snapshot
      refreshes the forecast, then make it pass. Update the "Conflict forecast" section of `docs/reference/run-state.md`
      to say a re-snapshot also refreshes the forecast.

### Phase 2: The runner's writers move onto the module

Complexity: high (sync's order of write, base move, forecast clear, and replay; close's rollback inside `Plan.Apply`;
usage sources a wrong choice would double count)

Risk: medium (sync, final, and close checkpoints shape the shipped branch, but sync, auto-close, materialize, and rollup
tests cover each end to end)

- [x] Move landing, integration, sync, and final onto the module and delete `saveCheckpoint`, `saveSyncCheckpoint`, and
      `saveFinalCheckpoint`; integration naming and the sync ref suffix move into the module. Add the table rows for
      these kinds, including the sync row that refreshes nothing and commits nothing.
- [x] Move `recordClose` and `foldSummary` onto the module as the close and summary kinds. First add a failing test that
      the record saved after auto-close has an empty step, then make it pass. Add the close rollback row, the
      task-keeps-its-record row, and the empty summary row. Add a short "Checkpoint kinds" paragraph to
      `docs/concepts/orchestrated-runs.md` near the checkpoint usage section, naming the kinds and which ones commit at
      once, and add the term **Checkpoint kind** to `GLOSSARY.md`.

## Reviews

- [x] Final review: claude@claude-opus-5-5
