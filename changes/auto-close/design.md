# Design: Close finished runs automatically before landing

## Context

When an orchestrated run finishes its final gate today, `runner.complete` (`internal/orchestrate/run.go:979`) runs three
steps in sequence inside the run worktree:

1. `writeCloseout` (`internal/orchestrate/closeout.go:106`) invokes one worker turn to write
   `changes/<slug>/closeout.md` and folds it into the last checkpoint. Failures are soft: a bad or missing close-out
   marks `run.Closeout.Status = CloseoutFailed` and still lets the run finish `Done`.
2. `writeRunSummary` (`internal/orchestrate/summary.go:336`) writes `changes/<slug>/summary.md`, folds it into the last
   checkpoint, and copies it to `.good-vibes/runs/<id>/summary.md`.
3. `finish` (`internal/orchestrate/run.go:1058`) marks `run.Status = Done`, reads `design.md` from the worktree to print
   `done/total tasks`, and removes the worktree in real-commit modes (`unsigned`/`sign`).

Landing (`internal/cli/land.go`) then replays checkpoints onto `run.Branch`, opens the landing screen (where the person
can cycle grouping and sign commits), merges or checks out the branch, and prints `next: good-vibes done <slug>`.

```mermaid
flowchart LR
  subgraph orchestrate[internal/orchestrate]
    FG[finalGate] --> CO[writeCloseout] --> SUM[writeRunSummary] --> FIN[finish]
  end
  subgraph cli[internal/cli]
    REPLAY[replayForLanding] --> LAND[landSession / TUI] --> HINT["next: good-vibes done"]
    DONE[done.go: PlanDone + provenance + cleanupRun]
  end
  FIN --> REPLAY
  HINT -.manual.-> DONE
```

### Constraints and invariants

- **Package layering (`ARCHITECTURE.md`).** `internal/orchestrate` cannot import `internal/cli`. Today, ADR provenance
  collection (`doneProvenance`, `collapseTouchedDirs`, `collectRelatedDocIDs`, `handoffFilesTouched`) lives unexported
  in `internal/cli/done.go:299-544`. Both `cli` and `orchestrate` already import `internal/change` and `internal/docs`.
- **Worktree vs. project name in `docs index`.** `docs.Tree.WriteIndex(projectName, navPath)`
  (`internal/docs/index.go:199`) writes `# <projectName>` at the top of `docs/llms.txt` and `docs/decisions/llms.txt`.
  Inside `.good-vibes/worktrees/<slug>`, `filepath.Base(worktree.Dir)` is `<slug>`, not the repository name. The caller
  must pass `filepath.Base(r.opts.ProjectDir)` and refresh maps only when the repository already maintains them
  (`docs/llms.txt` exists or `docs.nav` is configured), matching `docs.Tree.StaleIndexes`.
- **Untracked `changes/<slug>/` on the main checkout.** `gitx.Repo.InspectLanding` (`internal/gitx/land.go:77`) derives
  blockers from `git diff --name-only HEAD...<branch>`. When a run deletes `changes/<slug>/` before landing and the main
  checkout holds an *untracked* copy of `changes/<slug>/`, neither `HEAD` nor `<branch>` contains those paths, so git
  merge leaves the stale untracked folder behind unless landing explicitly moves matching `run.ChangeCopy` paths aside.
- **Task count in `finish()`.** `runner.finish()` reads `design.md` from the worktree to report `done/total tasks`.
  After auto-close removes `changes/<slug>/`, `design.md` no longer exists in the worktree, so task counts must be
  captured before `autoClose()` runs.
- **Checkpoint ordering.** `CommitPlans` (`internal/orchestrate/commit.go:127`) rejects `checkpoint.Phase < phase`.
  Non-task checkpoints (such as `Final`) file under `last.Number` with `Task: 0`.
- **Pre-close git history.** `good-vibes pr-body` resolves Proposal and Design permalinks with
  `gitx.Repo.LastCommitWithPath`. Keeping `close` as its own checkpoint after the last task/final checkpoint preserves
  `changes/<slug>/proposal.md` and `changes/<slug>/design.md` in earlier commits under `--per task` and `--per phase`.

## Approach

### Configuration and run state

Extend `config.CloseoutConfig` (`internal/config/config.go` and `internal/config/defaults.toml`):

```go
type CloseoutConfig struct {
    Enabled   bool   `toml:"enabled"`
    Worker    string `toml:"worker"`
    AutoClose bool   `toml:"auto_close"` // default true
}
```

Add `CloseState` and `Checkpoint.Close` in `internal/orchestrate/state.go`:

```go
const (
    ClosePending = "pending"
    CloseDone    = "closed"
    CloseSkipped = "skipped"
    CloseFailed  = "failed"
)

type CloseState struct {
    Status  string `json:"status"`             // pending, closed, skipped, failed
    ADRPath string `json:"adr_path,omitempty"` // repo-relative slash path when closed
    Reason  string `json:"reason,omitempty"`   // why skipped or failed
}
```

- `Run.Close *CloseState` (`json:"close,omitempty"`): initialized to `&CloseState{Status: ClosePending}` at run start
  only when `cfg.Implement.Closeout.Enabled && cfg.Implement.Closeout.AutoClose`. Older runs and runs with either key
  disabled keep `Run.Close == nil` and never auto-close on resume.
- `Checkpoint.Close bool` (`json:"close,omitempty"`): marks the checkpoint written by `autoClose()`.
- `orchestrate.CloseLine(run *Run) string`: mirrors `CloseoutLine(run)` for `summary.md` and `good-vibes status <slug>`.

### Shared provenance in `internal/change`

Move the pure provenance helpers out of `internal/cli/done.go` into `internal/change/provenance.go`:

```go
func BuildDoneProvenance(
    changesRel, docsRel, slug string,
    scan docs.Scan,
    changedPaths []string,
    ch *Change,
) DoneProvenance

func HandoffFilesTouched(handoffsDir string) []string
```

`internal/cli/done.go` calls `change.BuildDoneProvenance` using its existing git-diff-or-handoffs lookup; `orchestrate`
calls the exact same function inside the worktree using `r.worktree.ChangedBetween(r.run.Base, "HEAD")` (or
`ChangedFrom(r.run.Base)` against the pre-close tree). Zero duplicated path-collapsing or bullet-parsing code.

### Orchestrator auto-close step (`internal/orchestrate/autoclose.go`)

```mermaid
sequenceDiagram
  participant R as runner.complete
  participant WT as run worktree
  participant CH as change.Store
  participant DOCS as docs.Tree
  participant ST as orchestrate.Store

  R->>R: writeCloseout + writeRunSummary
  R->>R: capture done/total tasks from design
  R->>WT: preTree = Tree()
  alt closeout not written or no decision doc type
    R->>ST: Close = {Status: skipped, Reason}
  else ready to plan
    R->>CH: PlanDone(slug, worktree ADRPath, id-clash check, provenance)
    alt PlanDone error
      R->>ST: Close = {Status: failed, Reason}
    else PlanDone ok
      R->>CH: plan.Apply() (writes ADR, deletes changes/<slug>/)
      opt docs/llms.txt exists or docs.nav set
        R->>DOCS: WriteIndex(projectName, cfg.Docs.Nav)
      end
      alt index or snapshot error
        R->>WT: ResetToTree(preTree)
        R->>ST: Close = {Status: failed, Reason}
      else ok
        R->>WT: Snapshot("refs/good-vibes/<slug>/close")
        R->>R: append Checkpoint{Close: true} + materialize()
        R->>ST: Close = {Status: closed, ADRPath}
      end
    end
  end
  R->>ST: rewrite .good-vibes/runs/<id>/summary.md with Close line
  R->>R: finish(done, total)
```

Key behaviors:

- **Atomicity via `preTree`:** If writing the docs index or snapshotting fails after `plan.Apply()`,
  `ResetToTree(preTree)` restores `changes/<slug>/` and removes the partial ADR so the worktree stays ready for manual
  `good-vibes done`.
- **Re-writing the run-folder summary:** `writeRunSummary` runs first so `changes/<slug>/summary.md` supplies
  `## Docs checked` to `PlanDone` and lands inside the pre-close checkpoint. After `autoClose` settles `r.run.Close`,
  `rewriteRunFolderSummary` updates `.good-vibes/runs/<id>/summary.md` (without touching the deleted change folder) so
  the post-run summary printed by `implement` includes the `- Close: closed (docs/decisions/<slug>.md)` (or
  skipped/failed) line.
- **Real-commit modes (`unsigned` / `sign`):** `r.materialize()` replays the updated checkpoints list including `close`,
  writing the close commit onto `run.Branch` before `finish()` removes the worktree.

### Commit replay (`internal/orchestrate/commit.go`)

Add `closeCommitMessage(run, checkpoint)`:

- Subject: `Close <slug> into ADR`
- Body: `Write <ADRPath> and remove changes/<slug>/.` (wrapped at 72 cols)
- Trailers: `Change`, `ADR`, `Ticket` (no `Phase` trailer, matching `final`).

Grouping rules:

- `PerTask`: emits the `close` checkpoint as its own final commit.
- `PerPhase`: flushes the last phase commit, then emits the `close` checkpoint as its own commit (same pattern as
  `checkpoint.Final`).
- `PerSquash`: folds the final tree (with ADR, updated index, and deleted change folder) into the single commit,
  appending `- Close: wrote <ADRPath> and removed changes/<slug>/` to the body.

`summary.go` skips `checkpoint.Close` when counting per-phase checkpoints so phase totals stay strictly task/review
checkpoints.

### Landing and main-tree cleanup (`internal/gitx/land.go`, `internal/cli/land.go`)

```mermaid
flowchart TD
  INSPECT["InspectLanding(..., cleanChangePrefix)"] --> DIFF[pathsBetween HEAD...branch]
  INSPECT --> UNTRACKED["untracked/dirty files under changes/&lt;slug&gt;/ (when auto-closed)"]
  DIFF --> CLASS{classify blocker}
  UNTRACKED --> CLASS
  CLASS -->|matches run.ChangeCopy or branch blob| SAFE[SafeBackups -> main-backup + prune empty dir]
  CLASS -->|under changes/slug, edited after start| STALE[StaleChange -> recovery view asks before backup]
  CLASS -->|other path| DIRTY[DirtyConflicts -> recovery view stash]
```

- Extend `gitx.Repo.InspectLanding` (or pass a `cleanChange bool` option) so when
  `run.Close != nil && run.Close.Status == CloseDone`, any dirty or untracked files under `changes/<slug>/` in the main
  checkout are included in blocker classification even though `<branch>` no longer contains `changes/<slug>/`. Unchanged
  files matching `run.ChangeCopy` move cleanly to `.good-vibes/runs/<id>/main-backup/` and the empty `changes/<slug>/`
  directory is removed; hand-edited files under `changes/<slug>/` trigger the existing `StaleChange` recovery option so
  edits are never silently lost.
- After a successful merge or checkout of an auto-closed run:
  - `landSession.printDone()` (and non-interactive `land()`) prints `closed: <ADRPath>` instead of
    `next: good-vibes done <slug>`.
  - Call `c.cleanupRun(dir, cfg.Change.BranchPrefix, run.Slug)` to delete `refs/good-vibes/<slug>/*` checkpoint refs,
    leftover lane worktrees/branches, and the merged local run branch (cleanup errors warn on stderr without undoing the
    landing).
  - If the person chose `keep` (`b`), checkpoint refs stay intact so `good-vibes commit` and `good-vibes sign` still
    work.

### Rejected options

- **Close inside the landing TUI on demand.** Adds a second signing pass whenever a person signs before closing and
  splits close logic across the TUI, CLI, and non-interactive land paths.
- **Run `good-vibes done` on the main checkout after merge.** Leaves unstaged files on `main` (forcing a manual commit)
  and does not help PR workflows where the ADR must be committed on the feature branch before pushing.
- **Fold the close edits into the last task checkpoint instead of a dedicated `close` checkpoint.** Erases `proposal.md`
  and `design.md` from every commit on the branch when the change was untracked on `main`, breaking `pr-body`
  permalinks.

## Verification

- **Unit tests (`internal/change`, `internal/orchestrate`):**
  - `BuildDoneProvenance` matches existing `done.go` behavior (git diff dirs, handoff fallback, `Docs checked` related
    doc ids, ignoring `changes/<slug>/`, `.good-vibes/`, and `docs/`).
  - `CommitPlans` with a `Close: true` checkpoint: `PerTask` and `PerPhase` emit a separate final close commit with
    `Change`/`ADR`/`Ticket` trailers and no `Phase` trailer; `PerSquash` folds it into one commit with a close bullet;
    prior task/phase trees still hold `changes/<slug>/proposal.md` and `design.md`.
  - `autoClose` happy path: writes ADR with `touched`, `related`, and `Docs checked`, updates `docs/decisions/llms.txt`
    with `# <projectName>` (not the worktree folder name), skips creating `llms.txt` when the project does not use one,
    deletes `changes/<slug>/`, records the `close` checkpoint, sets `run.Close.Status = CloseDone`, updates run-folder
    `summary.md`, and preserves `done/total` task counts in `finish()`.
  - Soft-failure paths: close-out failed/disabled -> `CloseSkipped`; existing ADR / doc-id clash -> `CloseFailed` with
    worktree unchanged; simulated index error -> worktree reset to `preTree`, `changes/<slug>/` intact, run still
    finishes `Done`.
  - Resume idempotency: resuming a run with `Close == nil` (pre-feature or `auto_close = false`) or `CloseDone` never
    runs `autoClose` twice.
- **Integration tests (`internal/gitx`, `internal/cli`):**
  - End-to-end orchestrated run with fake harness -> auto-close writes ADR + `close` checkpoint -> `implement` replays
    and lands via `merge` and via `checkout`:
    - Untracked `changes/<slug>/` matching `ChangeCopy` is moved to `main-backup/` and empty folder pruned.
    - Hand-edited `changes/<slug>/proposal.md` on `main` triggers `StaleChange` recovery instead of silent deletion.
    - `closed: docs/decisions/<slug>.md` is printed instead of `next: good-vibes done <slug>`.
    - Checkpoint refs are cleaned up after merge/checkout, and kept after `keep`.
    - `good-vibes pr-body <slug>` after merge resolves Proposal, Design, and ADR permalinks via git history.
  - Real-commit mode (`implement.commit = "unsigned"`): close commit is materialized directly onto `run.Branch`.
  - `status <slug>` prints `close: closed (...)` / `skipped (...)` / `failed (...)`.
- Standard checks: `go test -race ./...`, `golangci-lint run ./...`, `good-vibes docs generate --check`,
  `good-vibes docs names`, `good-vibes docs fences`, `good-vibes check auto-close`.

## Risks

- **Stale untracked `changes/<slug>/` left behind on main.** Covered by extending `InspectLanding` to classify untracked
  `changes/<slug>/` files when `run.Close.Status == CloseDone`, with tests for both clean-copy backup and hand-edited
  `StaleChange` recovery.
- **Wrong project heading in `docs/decisions/llms.txt`.** Running `WriteIndex` inside `.good-vibes/worktrees/<slug>`
  would write `# <slug>` if `filepath.Base(worktree.Dir)` were passed. Pass `filepath.Base(r.opts.ProjectDir)` and
  assert the exact `# <repo>` header in tests.
- **Deleting `changes/<slug>/` breaks `finish()` or `runview`.** `finish()` must capture task counts before
  `autoClose()` removes `design.md`, and `runview` / `status` must handle a `Done` run whose worktree has been removed
  and whose change is closed.
- **Line-count budget pressure on living docs.** `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` are
  near their line budgets (`docs lint`); keep doc additions tight and trim redundant prose nearby when updating them.

## TODO

### Phase 1: Config, run state, and shared provenance

Complexity: low (adds config/state fields and moves existing provenance helpers into `internal/change`) Risk: low (pure
helpers with unit tests)

- [x] Add `implement.closeout.auto_close` (default `true`) to `internal/config/config.go`,
      `internal/config/defaults.toml`, and config tests, and add `CloseState` (`ClosePending`, `CloseDone`,
      `CloseSkipped`, `CloseFailed`), `Run.Close`, `CloseLine`, and `Checkpoint.Close` to
      `internal/orchestrate/state.go`.
- [x] Move the pure ADR provenance helpers (`BuildDoneProvenance`, `HandoffFilesTouched`) from `internal/cli/done.go`
      into `internal/change/provenance.go`, wire `internal/cli/done.go` to use them, and add unit tests in
      `internal/change` covering git-diff dirs, handoff fallback, and `Docs checked` related doc IDs.

### Phase 2: Auto-close step and commit replay

Complexity: medium (post-gate auto-close lifecycle, rollback on error, and `Checkpoint.Close` replay) Risk: medium
(worktree-vs-main-tree git invariants and soft-failure recovery)

- [x] Implement `runner.autoClose` in `internal/orchestrate/autoclose.go` and invoke it from `runner.complete` after
      `writeRunSummary` (capturing `done/total` task counts before removing `changes/<slug>/`, refreshing existing docs
      indexes with the project directory's base name, rolling back to `preTree` on error, recording the `close`
      checkpoint, materializing real commits, and rewriting `.good-vibes/runs/<id>/summary.md`). Include unit tests for
      happy path, soft-skip/fail rollback, project-name index header, real-commit mode, and resume idempotency.
- [x] Teach `CommitPlans` (`internal/orchestrate/commit.go`) and `summary.go` to handle `Checkpoint.Close` (separate
      final commit under `PerTask` and `PerPhase` with `Change`/`ADR`/`Ticket` trailers, folded into `PerSquash`,
      excluded from phase checkpoint counts) with unit tests verifying pre-close trees retain `proposal.md` and
      `design.md`.

### Phase 3: Landing cleanup, status, and docs

Complexity: medium (landing preflight backup/cleanup, status rendering, and living docs) Risk: medium (preserves
`StaleChange` recovery while cleaning up auto-closed runs)

- [x] Extend `gitx.Repo.InspectLanding` (`internal/gitx/land.go`) and `internal/cli/land.go` for auto-closed runs:
      classify untracked/dirty main-tree files under `changes/<slug>/` against `run.ChangeCopy` (moving safe copies to
      `main-backup/` and pruning empty folders while preserving `StaleChange` recovery), print `closed: <ADRPath>`
      instead of `next: good-vibes done <slug>`, run `cleanupRun` after merge/checkout, and render `CloseLine` in
      `good-vibes status <slug>`. Add `gitx` and end-to-end CLI landing tests.
- [x] Docs: update `ARCHITECTURE.md` (Overview diagram and Invariants lifecycle to show orchestrated runs closing into
      an ADR inside the run worktree before landing), `docs/concepts/orchestrated-runs.md`,
      `docs/concepts/change-lifecycle.md`, and `docs/reference/config.md`, then run `good-vibes docs generate` and
      verify `good-vibes docs lint`, `docs names`, and `docs fences`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
