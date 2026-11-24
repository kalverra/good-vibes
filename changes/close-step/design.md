# Design: Close a change through one module

## Context

Two callers close a change today, and each builds most of the close itself:

- `internal/orchestrate/autoclose.go` (`runner.autoClose`) runs after the run summary, inside the run worktree. It
  checks the close-out status and decision doc type, scans docs, builds provenance from `Worktree.ChangedSince`, calls
  `change.PlanDone` with its own doc id check, applies, refreshes docs indexes (project name from
  `filepath.Base(ProjectDir)`), snapshots a `close` checkpoint, calls `r.materialize()`, and on failure resets the
  worktree to the pre-close tree. It writes `Run.Close` (`CloseState`).
- `internal/cli/done.go` (`command.done`) runs on the main checkout. It builds three `change.DoneCheck` closures
  (unfinished run, final gate unless forced, doc id clash), gathers provenance from the run branch diff with a handoff
  `Files touched` fallback, calls `PlanDone`/`Apply` per slug in `OrderDone` order, prints a hand-kept `forcedSkips`
  string, and calls `cleanupRun`. It does not refresh the docs index, so `check` (which uses `gitx.Repo.ProjectName`)
  then reports a stale index.

`change.PlanDone` owns the change-level checks (rejected, unfinished tasks and reviews, close-out sections, ADR already
exists) and folds `Force` into each by hand. `change` cannot import `orchestrate`, `docs` scans, or `gitx`, which is why
run checks arrive as closures.

Readers of the outcome:

| Reader                                                | Reads                                                                           |
| ----------------------------------------------------- | ------------------------------------------------------------------------------- |
| `orchestrate/run.go` `isAutoClosed`, `complete`       | `Close.Status == CloseDone`; `complete` then calls `finish(0, 0)`               |
| `orchestrate/commit.go` `closeADRPath`                | `Close.ADRPath`, then `Run.ADRPath`, then hard-coded `docs/decisions/<slug>.md` |
| `orchestrate/state.go` `CloseLine`, `closeout.go` `CloseoutLine` | status strings, for summary, report, and `status`                     |
| `cli/land.go` `isAutoClosed` (copy), `closeHint`, `finishAutoClosedLanding` | `Close.Status`; `closeHint` hard-codes `changes/<slug>/closeout.md` |
| `cli/change_cmds.go` `currentRun`                     | the `cli` copy of `isAutoClosed`                                                |

The 0/0 bug: `complete` short-circuits to `finish(0, 0)` when `Close.Status == CloseDone`. That state is reachable when
`finish` fails or the process dies after `autoClose` saved. The real counts were read by `taskCounts` before the folder
was deleted and never saved.

Dependencies this design builds on:

- **change-record:** `change.ADRPath(decisionsDir, slug)` and `change.ADRFile(slug)` are the only ADR path spellings.
  `ReadRecord` is lenient and does no checks, so the strict close-out checks stay in `PlanDone`.
- **run-branch-materialize:** `orchestrate.Materialize(repo, run, opts)` replays checkpoints, sets `CommitPer` and
  `BranchHead`, and never saves. The run loop calls it for the close commit.

## Approach

### Placement

A new package, `internal/closing`, owns closing a change. It imports `change`, `config`, `docs`, and `gitx`, all lower
layers. `orchestrate` and `cli` import it. It never imports `orchestrate`, so:

- run facts come in as a plain struct, which `orchestrate.Store` builds;
- the run-loop work that needs `Run` (snapshot, checkpoint, `Materialize`) comes in through one callback;
- the close state type moves into `closing`, and `orchestrate.Run.Close` holds `*closing.State` with the same JSON.

```mermaid
flowchart TD
  CLI[cli: done, land, status] --> ORCH[orchestrate: run loop, Store]
  CLI --> CLOSING[closing: check, close, outcome]:::new
  ORCH --> CLOSING
  CLOSING --> CHANGE[change: PlanDone, ADRPath, OrderDone]
  CLOSING --> DOCS[docs: scan, WriteIndex]
  CLOSING --> GITX[gitx: diff, tree, reset]
  CLOSING --> CFG[config: dirs, doc types]
  classDef new stroke-width:3px
```

**Rejected:** putting the module in `orchestrate`. No cycle, but a manual `done` on a change that never ran would route
through the run-loop package, and the close would sit next to 30 run files instead of alone and testable. **Rejected:**
keeping closures and only sharing helpers; the order and force rules stay with the callers.

### Interface

```go
package closing

// Tree is where a close runs: the main checkout or a run worktree.
type Tree struct {
    Dir      string
    Config   config.Config
    Worktree *gitx.Worktree // set inside a run: Apply rolls back on failure
}

// RunFacts are what the latest run says. A nil *RunFacts means the run
// itself is closing, so run checks do not apply. Auto-close passes facts with
// Base set and the run fields zero, which keeps provenance and skips the checks.
type RunFacts struct {
    ID         string
    Unfinished bool   // a run is still active on this change
    GateStage  string // "" when the run has no final gate
    Base       string // diff base for provenance
    Branch     string // diff head for provenance; "" uses Tree.Worktree
}

type Request struct {
    Slug  string
    Force bool
    Run   *RunFacts
}

// Prepare runs every check and renders the ADR. It writes nothing and
// returns one error naming every reason the change is not ready.
func Prepare(tree Tree, req Request) (*Plan, error)

// Record runs after the ADR, index, and folder removal are written.
// The run loop uses it to snapshot the close checkpoint and materialize.
type Record func(Result) error

// Apply writes the ADR, refreshes existing docs indexes, removes the change
// folder, then calls record (may be nil). With Tree.Worktree set, any error
// resets the worktree to the tree it had before Apply.
func (p *Plan) Apply(record Record) (Result, error)

type Result struct {
    ADRPath   string // project-relative slash path
    Removed   string // project-relative slash path of the change folder
    CommitSubject, CommitBody string
}

// ForcedSkips names the checks --force skips, in check order.
func ForcedSkips() []string

// Order is change.OrderDone, re-exported so callers need one package.
func Order(store *change.Store, slugs []string) ([]string, error)
```

`orchestrate` adds `func (s *Store) CloseFacts(slug string) (*closing.RunFacts, error)`, which reads `Unfinished` and
`Latest` and returns nil when the change has no run.

### One check table

Every check has a name and a force flag. `change.PlanDone` stops taking `Force` and `Checks`; it takes a skip set and
tags each problem with its check name. `closing` owns the table, builds the skip set from `Force`, and adds the checks
that need run facts or a docs scan.

| Order | Check            | Owner     | Skipped by `--force` |
| ----- | ---------------- | --------- | -------------------- |
| 1     | rejected         | `change`  | no                   |
| 2     | unfinished-tasks | `change`  | yes                  |
| 3     | open-reviews     | `change`  | yes                  |
| 4     | close-out        | `change`  | missing: yes; incomplete: no |
| 5     | existing-ADR     | `change`  | yes                  |
| 6     | unfinished-run   | `closing` | no                   |
| 7     | final-gate       | `closing` | yes                  |
| 8     | doc-id-clash     | `closing` | no                   |

`ForcedSkips` reads the table, so `done --force` prints
`forced: skipped unfinished-tasks, open-reviews, missing close-out, existing-ADR, final-gate`. Checks 6 and 7 run only
when `Request.Run` is non-nil.

### Provenance

`Prepare` gathers changed paths itself: `Worktree.ChangedSince(Run.Base)` when the tree is a worktree and `Run.Branch`
is empty, else `Repo.ChangedBetween(Base, Branch)` when both resolve, else the handoffs' `Files touched`. It then calls
`change.BuildDoneProvenance`, which keeps its signature but becomes package-internal to its one caller. Auto-close gains
the handoff fallback it lacked; `done` keeps its current result.

### Apply and rollback

```mermaid
sequenceDiagram
  participant C as caller
  participant P as closing.Plan
  participant W as gitx.Worktree
  participant R as Record callback
  C->>P: Apply(record)
  opt Tree.Worktree set
    P->>W: Tree() (pre-tree)
  end
  P->>P: write ADR, remove change folder
  P->>P: refresh docs indexes if docs/llms.txt or nav exists
  P->>R: record(result)
  alt any step fails
    opt Tree.Worktree set
      P->>W: Tree(), ResetToTree(pre-tree)
    end
    P-->>C: error
  else
    P-->>C: Result
  end
```

The index refresh uses `gitx.Repo.ProjectName()`, the same name `check` compares against, in both callers. A manual
`done` now leaves `check` clean.

### Close state

`closing` owns both status machines. `CloseoutState` keeps its `Worker` and `Usage` in `orchestrate`, but its `Status`
field becomes `closing.CloseoutStatus`, and its constants and line move to `closing`.

```mermaid
stateDiagram-v2
  state "close-out" as CO {
    [*] --> pending
    pending --> written: file valid
    pending --> failed: turn or repair failed
  }
  state "close" as CL {
    [*] --> cpending: auto-close on
    cpending --> closed: Apply ok
    cpending --> skipped: close-out not written, no decision type
    cpending --> cfailed: check refused or Apply failed
  }
  CO --> CL: run loop after summary
```

```go
type Status string // pending, closed, skipped, failed (same JSON values)

type State struct {
    Status     Status `json:"status"`
    ADRPath    string `json:"adr_path,omitempty"`
    Reason     string `json:"reason,omitempty"`
    TasksDone  int    `json:"tasks_done,omitempty"`  // phase 1
    TasksTotal int    `json:"tasks_total,omitempty"` // phase 1
}

func (s *State) Closed() bool                       // nil-safe
func (s *State) Skip(reason string)
func (s *State) Fail(err error)
func (s *State) Done(adrPath string, done, total int)
func Line(s *State) string                          // was CloseLine
func CloseoutLine(st CloseoutStatus, reason string) string

// SkipReason says why auto-close cannot start, or "" when it can.
func SkipReason(closeout *CloseoutStatus, cfg config.Config, dir string) string

// NextStep is the line after a landing: "closed: <adr>", "next: good-vibes
// done <slug>", or "next: write the close-out with the close skill, then
// good-vibes done <slug>". It reads the configured changes dir.
func NextStep(tree Tree, slug string, s *State) string

// CloseCommitBody is the close commit body; the commit fallback uses it.
func CloseCommitBody(adrPath, changeRel string) string
```

### Callers after the change

```mermaid
flowchart LR
  subgraph orchestrate
    AC[runner.autoClose: SkipReason, Prepare, Apply with Record, State transitions]
    REC[Record: Snapshot close ref, append checkpoint, Materialize]
    AC --> REC
    CMP[complete: State.Closed -> finish with saved counts]
  end
  subgraph cli
    DONE[done: CloseFacts, Prepare per slug, Order, Apply nil, cleanupRun]
    LAND[land: State.Closed, NextStep]
    STAT[status: State.Closed, Line, CloseoutLine]
  end
  AC --> CLOSING[closing]
  DONE --> CLOSING
  LAND --> CLOSING
  STAT --> CLOSING
```

- `autoClose` shrinks to: `SkipReason`; `Prepare` with `RunFacts{Base: run.Base}`, which reports no unfinished run or
  final gate but keeps the diff base for provenance; `Apply` with a `Record` that snapshots
  `refs/good-vibes/<slug>/close`, appends the `close` checkpoint, and calls `Materialize`, trimming the checkpoint on
  error; then `State.Done` or `State.Fail`, save, and rewrite the run-folder summary. `autoCloseDocIDCheck`,
  `rollbackAutoClose`, and `refreshDocsIndexes` are deleted.
- `done` keeps its batch shape, problem printing, and `cleanupRun`. `doneChecks`, `doneProvenance`,
  `gatherChangedPaths`, `runDiffPaths`, the `forcedSkips` const, and the `cli` `relSlash` go away.
- Both `isAutoClosed` copies become `run.Close.Closed()`. `closeHint` and `finishAutoClosedLanding`'s ADR line become
  `NextStep`. `closeADRPath` drops its hard-coded fallback: a close checkpoint only exists when `State.ADRPath` is set.
- `Run.ADRPath` stays: commit trailers read it before any close happens.

**Rejected:** a `Record` interface with Snapshot and Materialize methods. One callback is enough and keeps `Run` out of
`closing`. **Rejected:** `Apply` returning an undo function; the rollback belongs inside the module so no caller can
forget it.

## Verification

- **0/0 bug (phase 1):** a run test drives a run through auto-close, marks it `Running` as if `finish` died, resumes,
  and asserts the done line and Done event report the real `n/n tasks`. It fails before the fix.
- **One recipe:** table tests on `closing.Prepare` over a temp project: each check refuses alone with its message;
  `Force` skips exactly the table's forceable checks; an incomplete close-out is refused even with `Force`; a nil `Run`
  skips run checks; problems are joined in table order.
- **Same output:** existing `done` CLI tests and auto-close run tests pass with unchanged ADR bytes, printed lines
  (except the `forced:` line's new names), and checkpoint and commit messages.
- **Index refresh:** after `good-vibes done` on a repo with `docs/llms.txt`, `good-vibes check` reports no stale index.
  A repo without an index gets none.
- **Rollback:** a `Record` that errors leaves the worktree tree equal to the pre-close tree, the change folder present,
  no ADR file, and `State.Status == failed`. Same for a failing index write.
- **Provenance:** auto-close with no reachable base falls back to handoff `Files touched`; `done` from a run branch
  keeps today's `touched` list.
- **Readers:** `NextStep` honors a non-default `change.dir`; land prints `closed: <adr>` for a closed run; `status` and
  the run summary print the same `close` and `closeout` lines as before.
- **State JSON:** a `state.json` written before the change (no task counts) loads, and `CloseLine` output is unchanged.
- The configured `implement.verify` checks (tests, lint, docs lint) pass.

## Risks

- **Force drift during the move.** Moving force from `PlanDone`'s body to a skip set can skip a check that used to run.
  The `Prepare` table test lists every check with and without `Force`.
- **Rollback gaps.** If `Apply` resets before staging new files, an untracked ADR survives. Keep today's
  stage-then-reset order; the rollback test checks for the ADR file.
- **Resume of an old run.** A run saved before phase 1 has no counts; it reports `0/0` once, as today. The test covers a
  fresh run only.
- **Index refresh in `done` touches more files.** A person running `done` now sees `docs/llms.txt` change. The commands
  doc says so.
- **Conflicts with land-batch.** `land-batch` edits `cli/land.go` near `printDone`. This change only swaps two calls
  there; whichever lands second rebases.

## TODO

### Phase 1: Report real task counts after an auto-close resume

Complexity: medium (needs the run loop's resume path and where the folder disappears; one new persisted field) Risk: low
(a failing run test proves the bug; old state files still load)

- [x] Add a run test that resumes a run whose close already happened and expects the real `n/n tasks` in the done line
      and Done event; save the counts on `CloseState` in `autoClose` and have `complete` pass them to `finish`

### Phase 2: One close state and next step

Complexity: medium (moves a persisted type across packages and repoints five readers without changing their output)
Risk: medium (`state.json` shape and land and status text; covered by run, land, and status tests but a JSON tag slip
only shows on old files)

- [x] Create `internal/closing` with `State`, `Status`, `CloseoutStatus`, their transitions, `Line`, `CloseoutLine`,
      `SkipReason`, `NextStep`, and `CloseCommitBody`; point `Run.Close` and `CloseoutState.Status` at them with the
      same JSON; replace both `isAutoClosed` copies, `CloseLine`, `CloseoutLine`, `closeHint`, and the `closeADRPath`
      fallback; add a test that an old `state.json` loads and a `NextStep` test with a non-default `change.dir`

### Phase 3: Close through one module

Complexity: high (moves force rules, check order, provenance, and worktree rollback from two callers into one module; a
surface port can silently change which checks run) Risk: medium (folder deletion and worktree reset, but `done`,
auto-close, and new `Prepare` table tests cover every check and the rollback)

- [x] Add `closing.Prepare`, `Plan.Apply`, `Record`, `ForcedSkips`, and `Order` with the check table; change
      `change.PlanDone` to take a skip set and name each problem's check; add `orchestrate.Store.CloseFacts`; switch
      `good-vibes done` to them, which also refreshes an existing docs index; cover the table, force, and index refresh
      through `Prepare` and the `done` CLI tests
- [x] Switch `runner.autoClose` to `SkipReason`, `Prepare`, and `Apply` with a `Record` that snapshots the close
      checkpoint and calls `orchestrate.Materialize`; delete `autoCloseDocIDCheck`, `rollbackAutoClose`, and
      `refreshDocsIndexes`; cover rollback on a failing `Record` and the handoff provenance fallback
- [x] Docs: amend `ARCHITECTURE.md` "Code map" (Entry and flow, plus Orchestration and adapters) to show `closing` as
      the one module `cli` and `orchestrate` call to close a change; update `docs/reference/commands.md` (`done`
      refreshes the docs index, the new `forced:` names) and `docs/concepts/change-lifecycle.md` step 6; add a
      `Close state` term to `GLOSSARY.md` if the code coins it

## Reviews

- [x] Final review: claude@claude-opus-5-5
