# Design: Optimize the review loop and run efficiency

## Context

The orchestrator loop lives in `internal/orchestrate/` and drives worker and reviewer turns across phases and tasks:

- `internal/orchestrate/session.go` renders prompts and invokes harness adapters (`r.callHarness`) for worker and
  reviewer turns. It manages session keys (`reviewer-N-tM` for task-scoped sessions or `reviewer-N-pM` for phase-scoped
  sessions).
- `internal/orchestrate/prompts/reviewer.md` and `handoff-reviewer.md` are the embedded Markdown templates loaded by
  `loadReviewPrompts`. They currently receive `.Context` (from `implement.review_context`), `.Diff`, `.Verify`,
  `.Proposal`, `.Design`, and `.VerdictPath`.
- `internal/orchestrate/run.go` drives `loop()`, calling `r.task()` for each task and `r.endPhase()` at phase
  boundaries.
- `internal/orchestrate/task_totals.go` accumulates elapsed duration and USD spend under `taskMu`.
- `internal/orchestrate/state.go` defines `Checkpoint` and `Run` persisted to `.good-vibes/runs/<id>/state.json`.

Invariants: the binary owns checkboxes, checkpoints, verify runs, and worktree integrity. Reviewers must never modify
project files; their sole output is the verdict file.

## Approach

### 1. First-Turn-Only Review Context

In `internal/orchestrate/session.go`, `review()` and `reviewHandoff()` already blank `proposalBody` and `designBody`
when resuming an active session (`r.run.Sessions[sessionKey] != ""`). We extend this rule to `r.prompts.context`:

```go
proposal, designText, reviewContext := "", "", ""
if r.run.Sessions[sessionKey] == "" {
    proposal, designText, reviewContext = proposalBody, designBody, r.prompts.context
}
```

On follow-up rounds of the same task (or across tasks when `reviewer_session = "phase"`), the review context is omitted.

### 2. Tightened Reviewer Prompt Instructions

Update `internal/orchestrate/prompts/reviewer.md` and `handoff-reviewer.md`:

- Explicitly forbid running test suites, linters, or check commands: *"Verification has already run on this exact
  worktree (output above). Do not re-run tests, linters, or check commands."*
- Explicitly forbid reading back the verdict file:
  *"Once you write the verdict file, stop your turn immediately. Do not inspect the file you just wrote."*

### 3. Conditional Phase Handoff Reviews

In `internal/orchestrate/run.go`, `endPhase()` currently calls `reviewHandoff()` whenever `len(r.reviewers) > 0`. We
introduce `shouldReviewHandoff()`:

```go
func (r *runner) shouldReviewHandoff() bool {
    if len(r.reviewers) == 0 {
        return false
    }
    if r.opts.Config.Implement.ReviewerSession == "task" && (r.mode.Name == "simple" || r.mode.Name == "balanced") {
        return false
    }
    return true
}
```

In `simple` and `balanced` modes with task-scoped reviewers, `endPhase()` records the handoff, appends the binary's run
log, and snapshots the phase checkpoint without invoking reviewer harness turns. `intense` and `extreme`, custom modes,
or explicit `reviewer_session = "phase"` continue to run handoff reviews.

### 4. Checkpoint Token Tracking and Handoff Accounting

Extend `Checkpoint` in `internal/orchestrate/state.go`:

```go
type Checkpoint struct {
    ...
    InputTokens     int `json:"input_tokens,omitempty"`
    OutputTokens    int `json:"output_tokens,omitempty"`
    CacheReadTokens int `json:"cache_read_tokens,omitempty"`
}
```

In `internal/orchestrate/task_totals.go`, add token accumulators to `taskTotals`:

```go
type taskUsageTotals struct {
    duration        time.Duration
    costUSD         float64
    hasCost         bool
    inputTokens     int
    outputTokens    int
    cacheReadTokens int
}
```

`addTaskUsage(usage harness.Usage)` updates both USD cost and token metrics. `taskTotals()` returns the aggregated token
figures to `approve()` for saving into `Checkpoint`. `harness.Usage` carries `CacheReadTokens` as the cached subset of
`InputTokens`, populated by the harness narrators.

In `internal/orchestrate/run.go`, collect the end-of-phase worker handoff turn's usage in its own accumulator during
`endPhase()`, then fold its cost and tokens into the phase's final checkpoint, the same snapshot that already absorbs
the handoff tree.

### 5. Stale Binary Warning

At startup in `runner.setup()`:

1. Query `runtime/debug.ReadBuildInfo()` for the `vcs.revision` and `vcs.modified` settings. Missing build info means
   the binary carries no VCS stamping, so the check stays silent.
2. Resolve `repo.Head()` for `r.opts.ProjectDir`, then ask the repository whether HEAD is an ancestor of the binary's
   revision (`git merge-base --is-ancestor`, wrapped by `gitx.Repo.IsAncestor`).
3. If HEAD is an ancestor of the binary commit, the binary already contains HEAD and is current, so there is nothing to
   warn about. If the repository does not know the binary's revision, the binary was built from another checkout and
   there is nothing to compare, so the check stays silent too.
4. Otherwise the binary is behind HEAD (or its history has diverged from HEAD), so print a prominent warning through the
   run's report stream:
   `warning: good-vibes binary (%s) is behind HEAD (%s); build with 'go install ./cmd/good-vibes' to pick up recent changes`
   A binary built from a modified tree carries a `-dirty` suffix on its hash.

## Verification

- Unit tests in `internal/orchestrate/session_test.go` verifying `.Context` is populated on turn 1 and omitted on turn
  2.
- Unit tests in `internal/orchestrate/run_test.go` verifying handoff review skipping in `simple`/`balanced` modes with
  task-scoped sessions.
- Unit tests in `internal/orchestrate/state_test.go` verifying token serialization in `Checkpoint`.
- Unit tests for binary build revision detection.
- Complete repository check: `go test ./... && golangci-lint run && good-vibes docs lint`

## Risks

- **Reviewers lacking standards on resumed compaction:** If a reviewer session compacts its history, it will lose the
  coding standards text. Mitigation: the prompt continues to point to `designPath` and repository files on disk, and
  reviewer sessions default to task scope where compaction within a single task is rare.
- **Build info missing in non-module builds:** `debug.ReadBuildInfo()` returns empty settings when Go binaries are built
  without module or VCS stamping. Mitigation: treat empty build info as unknown and suppress the warning silently.

## TODO

### Phase 1: Reviewer context caching and prompt tightening

- [x] Send review context only on uninitialized reviewer sessions in `internal/orchestrate/session.go`
- [x] Update reviewer prompt templates in `internal/orchestrate/prompts/` to forbid redundant verification and verdict
      read-back
- [x] Add unit tests for reviewer context omission in `internal/orchestrate/prompt_templates_test.go`
- [x] Docs: update reviewer context and prompt instructions in `docs/concepts/orchestrated-runs.md`

### Phase 2: Conditional phase handoff reviews

- [x] Add `shouldReviewHandoff` in `internal/orchestrate/run.go` to skip handoff reviews in `simple` and `balanced`
      modes
- [x] Add unit tests for handoff review skipping in `internal/orchestrate/run_test.go`
- [x] Docs: document handoff review criteria in `docs/concepts/orchestrated-runs.md`

### Phase 3: Token usage tracking and handoff spend in run state

- [x] Add token count fields to `Checkpoint` in `internal/orchestrate/state.go` and accumulators in
      `internal/orchestrate/task_totals.go`
- [x] Record worker handoff usage in `endPhase` in `internal/orchestrate/run.go`
- [x] Add unit tests for checkpoint token tracking in `internal/orchestrate/state_test.go`
- [x] Docs: update run checkpoint schema description in `docs/concepts/orchestrated-runs.md`

### Phase 4: Stale binary build check

- [x] Implement build revision check against repository HEAD in `internal/orchestrate/run.go`
- [x] Add unit tests for build revision comparison in `internal/orchestrate/run_test.go`
- [x] Docs: none (internal developer warning)
