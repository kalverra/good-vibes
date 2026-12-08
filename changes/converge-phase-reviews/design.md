# Design: Converge task and phase reviews across rounds and resumes

## Key decisions

**Approach:** Reuse the final gate's follow-up machinery — saved review state keyed by a git tree, a shared follow-up
prompt block, and one findings splitter — for task and phase reviews. A separate phase-only path would drift from the
gate, while reusing `implement.final.*` would tie the two budgets together.

**Touches:** `internal/orchestrate` state, lane review, prompts, policy, closeout, and summary, plus config defaults.
The final gate's behavior, existing saved `state.json` files, and the cache-friendly prompt order must not change.

**Done when:** A task or phase review that rejects once and then resumes in a fresh session still gets round 1's
findings and fix diff, and past `blocking_after` only the late-blocking categories keep the review open.

## Context

`converge-review-loop` introduced two mechanisms for the final gate in `internal/orchestrate`:

- **Follow-up rounds** (`finalFollowUpContext` in `internal/orchestrate/final.go`, `finalFollowUp` in
  `internal/orchestrate/prompt.go`, and `## Follow-up round` in `internal/orchestrate/prompts/final-reviewer.md`). After
  round 1, `GateState` stores `Reviewed` (a git tree SHA from `worktree.Tree()`), `Findings`, and `Verdicts`. Each later
  round diffs from `GateState.Reviewed` into a `-fix` packet and tells the reviewer to confirm prior findings, review
  the fix diff in full, and raise issues in untouched code only for `[Correctness]` bugs.
- **Late-round narrowing** (`implement.final.blocking_after` and `implement.final.late_blocking` in
  `internal/config/config.go`, `Policy.splitFinalFindings` in `internal/orchestrate/policy.go`, and
  `GateState.FollowUps` in `internal/orchestrate/state.go`). Past `blocking_after`, findings outside `late_blocking`
  move to `GateState.FollowUps` and flow into `closeout.go` and `summary.go`.

Task and phase reviews in `internal/orchestrate/lane.go` (`task`, `reviewPhase`, and `review`) do not share either
mechanism:

```mermaid
flowchart TD
  LANE[lane: task / reviewPhase] --> REV[lane.review: full scope diff packet]
  REV --> PROMPT[prompts/reviewer.md: no FollowUp block]
  REV --> OUT[issues: every finding blocks]
  OUT --> FB[fileFeedback: writes all findings to feedback.md]
  OUT -->|max_rounds hit| STOP[runner stops]
  STOP -->|resume| RESUME[run.go: Round = 1 + clearHerdrSessions]
  RESUME --> LANE
```

Two constraints shape the design:

- **Herdr session loss on resume is structural.** `clearHerdrSessions` (`internal/orchestrate/run.go`) deletes worker
  and reviewer session tokens on resume because Herdr tokens live in the old process's memory. Continuity across resume
  must come from `state.json` and git tree objects, not from keeping a Herdr process alive.
- **Cache-friendly prompt ordering.** `prompts/reviewer.md` places stable sections (`## Review standards`,
  `## Proposal`, `## Design`) ahead of dynamic per-round sections (`## Verify`, `## Diff since ...`). New per-round
  follow-up content must stay after `## Verify` so fresh sessions preserve the shared prefix.

## Approach

### 1. Per-scope review state and follow-up turns

Add `ReviewState` and `FollowUps` to `Cursor` in `internal/orchestrate/state.go`:

```go
type ReviewState struct {
	Rounds   int           `json:"rounds,omitempty"`
	Reviewed string        `json:"reviewed,omitempty"`
	Findings []GateFinding `json:"findings,omitempty"`
	Verdicts []string      `json:"verdicts,omitempty"`
}
```

On `Cursor`:

- `Review *ReviewState` (`json:"review,omitempty"`) holds the active task or phase review's cumulative history.
- `FollowUps []GateFinding` (`json:"follow_ups,omitempty"`) holds deferred non-blocking findings from task and phase
  reviews on this lane.

Lifecycle of `Cursor.Review`:

```mermaid
stateDiagram-v2
  [*] --> Empty: start task or phase review
  Empty --> Active: round 1 completes with blocking findings\n(Rounds=1, Reviewed=tree, Findings, Verdicts)
  Active --> Active: follow-up round completes with blocking findings\n(Rounds++, update Reviewed, Findings, Verdicts)
  Active --> Active: stop at max_rounds and --resume\n(Cursor.Round=1, Herdr sessions cleared,\nCursor.Review preserved)
  Active --> Empty: task or phase approves / beginPhase\n(Cursor.Review=nil)
  Empty --> Empty: round 1 approves\n(Cursor.Review=nil)
```

- `Cursor.Review` is **never** cleared on `--resume`. When a run stops at `max_rounds` and resumes, `Cursor.Round`
  resets to `1` to grant a new retry window, while `Cursor.Review.Rounds`, `Reviewed`, `Findings`, and `Verdicts` stay
  intact.
- `Cursor.Review` is cleared in `l.approve(...)` (task approval), in `reviewPhase`'s `approve` callback (phase review
  approval), and in `beginPhase(...)`.
- Generalize `finalFollowUp` in `internal/orchestrate/prompt.go` into `reviewFollowUp` (used by both `reviewerPrompt`
  and `finalReviewerPrompt`).
- Add `l.reviewFollowUpContext(state *ReviewState, stem string) (reviewFollowUp, error)` in
  `internal/orchestrate/lane.go`. When `state != nil && state.Reviewed != ""`, it computes
  `l.worktree.DiffSince(state.Reviewed)` and writes the fix packet under `stem + "-fix"` via `l.writeDiffPacket`.
- In `internal/orchestrate/prompts/reviewer.md`, add `{{if .FollowUp.Active}}` (`## Follow-up round`) between
  `## Verify` and `## Diff since ...`. It lists the prior verdict file paths, the prior findings, and the fix diff
  packet, and instructs the reviewer to verify each fix, review the fix diff in full, and raise a new finding in
  untouched code only for a `Correctness` bug.

### 2. Config, policy, and late-round narrowing

Add top-level review narrowing keys parallel to `implement.final.*`:

- `internal/config/config.go` (`ImplementConfig`) and `internal/config/defaults.toml`:
  - `implement.blocking_after = 2` (must be `>= 0`)
  - `implement.late_blocking = ["Correctness", "Docs"]` (no empty entries)
- `internal/orchestrate/state.go` (`RunSettings`):
  - `BlockingAfter *int` (`json:"blocking_after,omitempty"`)
  - `LateBlocking []string` (`json:"late_blocking,omitempty"`)
  - `nil` preserves config fallback for older saved runs; non-nil preserves the saved value (including `0` or `[]`).
- `internal/orchestrate/policy.go` (`Policy`):
  - `BlockingAfter int` and `LateBlocking []string`, populated from saved settings or config.
  - Extract one pure
    `splitFindings(findings []GateFinding, round, blockingAfter int, lateBlocking []string) (blocking, deferred []GateFinding)`
    helper, called by both `Policy.splitReviewFindings(findings, round)` and
    `Policy.splitFinalFindings(findings, round)`.
  - Findings without a readable `[Category]` always block.

### 3. Recording review outcomes, filtering feedback, and surfacing follow-ups

```mermaid
sequenceDiagram
  participant L as lane (task / reviewPhase)
  participant P as Policy.splitReviewFindings
  participant C as Cursor (Review & FollowUps)
  participant F as feedback.md / design.md

  L->>L: run reviewers with reviewFollowUpContext(cur.Review)
  L->>C: cur.Review.Rounds++
  L->>P: splitReviewFindings(gateFindings(verdicts, nil), cur.Review.Rounds)
  P-->>L: blocking, deferred
  L->>C: appendFollowUps(&cur.FollowUps, deferred)
  L->>C: save Reviewed = worktree.Tree(), Findings = blocking, Verdicts = paths
  alt len(blocking) == 0
    L->>F: tick ## Reviews boxes (phase scope) & approve
    L->>C: cur.Review = nil
  else len(blocking) > 0
    L->>F: write only blocking findings to feedback.md
  end
```

Key details in `internal/orchestrate/lane.go`, `group.go`, `closeout.go`, and `summary.go`:

- **Filtered feedback:** When a round past `blocking_after` returns both blocking and deferred findings,
  `outcome.verdicts` passed to `fileFeedback` strips the deferred issues from each verdict's `Issues` slice (preserving
  `Intent` and `Good`) so the worker only fixes blocking findings.
- **Phase review checkboxes:** When `reviewPhase` approves because every remaining finding was deferred to `FollowUps`,
  `tickApprovedReviews` marks each reviewer with zero blocking findings as approved so `## Reviews` in `design.md` does
  not leave unticked boxes that block `good-vibes done`.
- **Parallel groups:** In `internal/orchestrate/group.go`, cloning lane state clones `Review` and `FollowUps`, and
  landing a lane merges `saved.FollowUps` into `r.run.FollowUps` via the shared deduplicating `appendFollowUps` helper.
- **Close-out and summary:** Add `Run.AllFollowUps() []GateFinding` on `Run`, combining `r.FollowUps` and
  `r.Gate.FollowUps` without duplicates. Use `r.run.AllFollowUps()` in `closeout.go` (`closeoutPrompt`) and `summary.go`
  so task and phase follow-ups appear in `## Follow-ups` and the run summary even when the final gate produced none.

### Trade-offs and rejected options

- **Dedicated `implement.blocking_after` / `implement.late_blocking` vs. reusing `implement.final.*`:** Keeping separate
  keys with the same defaults (`2`, `["Correctness", "Docs"]`) lets a project tighten or relax task/phase reviews
  independently of the final gate without surprising existing `implement.final.*` configs.
- **Shared `reviewFollowUp` and `splitFindings` vs. separate phase-only code:** Reusing the final gate's follow-up
  struct, verdict parser (`gateFindings`), and splitting rule keeps one behavior across all three review scopes and
  avoids drift.
- **Storing `Reviewed` as a `worktree.Tree()` SHA vs. requiring a git commit:** Task reviews run before `l.approve`
  commits the checkpoint. `worktree.Tree()` already powers `GateState.Reviewed` and works on uncommitted working trees.

## Verification

- Standard unit, lint, and docs checks: `go test ./...`, `golangci-lint run ./...`, `good-vibes fix`, and
  `good-vibes check converge-phase-reviews`.
- **Follow-up prompt continuity (task and phase):** Fake-adapter run tests where round 1 raises findings, worker fixes
  them, and round 2 receives `## Follow-up round` with round 1's verdict path, findings, and the `-fix` diff packet
  containing only the fix changes (while keeping `## Review standards` and `## Design` ahead of `## Follow-up round`).
- **Herdr-style resume continuity:** Run test with `max_rounds = 1` or `2` that stops after a rejection, clears saved
  reviewer sessions (simulating `clearHerdrSessions`), and resumes. Assert the resumed fresh reviewer still receives
  `## Follow-up round` with the prior findings and fix diff, and that `Cursor.Review.Rounds` continues from its saved
  count rather than resetting to `1`.
- **Late-round narrowing and approval:**
  - Round `<= blocking_after`: `[Architecture/Design]` and `[Tests]` findings block.
  - Cumulative round `> blocking_after` (including across a resume): `[Architecture/Design]`, `[Tests]`, and
    `[Naming/Comments]` findings move to `Cursor.FollowUps`, the task or phase approves, `## Reviews` boxes are ticked,
    and `Cursor.Review` clears.
  - Cumulative round `> blocking_after` with a `[Correctness]` finding (or a finding with no bracketed category) plus a
    deferred `[Tests]` finding: the review stays open, the `[Tests]` finding moves to `FollowUps`, and `feedback.md`
    lists only the blocking finding.
- **Parallel group and close-out/summary integration:** Parallel lane test verifying lane `FollowUps` merge into
  `Run.FollowUps` on land, and close-out/summary tests verifying `Run.AllFollowUps()` renders task/phase follow-ups in
  the close-out prompt and run summary both with and without final-gate follow-ups.
- **Backward compatibility:** Loading a saved `state.json` without `review`, `follow_ups`, `blocking_after`, or
  `late_blocking` falls back to config defaults and behaves cleanly.

## Risks

- **Stale `Cursor.Review` leaking into the next task or phase:** If `Cursor.Review` is not cleared on approval or
  `beginPhase`, the next task's round 1 would falsely start in follow-up mode with the previous task's findings and
  tree. Mitigation: clear `Cursor.Review` at every approval and phase boundary, and test a two-task sequence where task
  1 rejects once before approving and task 2 starts with `FollowUp.Active == false`.
- **Unticked `## Reviews` checkbox on deferred phase approval:** If a phase reviewer returns `verdict: changes` with
  only non-blocking findings past `blocking_after` and its checkbox stays unticked, `good-vibes done` fails. Mitigation:
  compute per-reviewer approval from remaining blocking findings and assert ticked `## Reviews` boxes in the deferred
  phase-approval test.
- **Custom reviewer prompt templates omitting `.FollowUp`:** A project overriding `implement.prompts.reviewer` will not
  render `## Follow-up round` until updated, though it will still get late-round narrowing. This matches how
  `final-reviewer.md` already treats `.FollowUp` as additive.

## TODO

### Phase 1: Persist per-scope review state and wire follow-up rounds

Complexity: medium (coordinates saved cursor state, worktree tree snapshots, follow-up diff packet building, and prompt
rendering across task, phase, and resume paths while preserving cache-friendly prompt ordering)

Risk: medium (touches persistent run state and the active task/phase review loop; fake-adapter and real-git orchestrator
tests cover state transitions and prompts)

- [x] Add `ReviewState` (`Rounds`, `Reviewed`, `Findings`, `Verdicts`) and `FollowUps` to `Cursor` in
      `internal/orchestrate/state.go`, preserve `Cursor.Review` across resume when `Round` resets and Herdr sessions
      clear, clear it on task approval, phase-review approval, and `beginPhase`, clone it in
      `internal/orchestrate/group.go`, and generalize `finalFollowUp` into `reviewFollowUp` in
      `internal/orchestrate/prompt.go` with unit tests for state persistence and reset.
- [x] Build `-fix` follow-up diff packets from `Cursor.Review.Reviewed` in `internal/orchestrate/lane.go`, pass
      `FollowUp` into `reviewerPrompt`, add `## Follow-up round` to `internal/orchestrate/prompts/reviewer.md` after
      `## Verify`, record `Rounds`, `Reviewed`, `Findings`, and `Verdicts` after each task and phase review, update
      `docs/concepts/orchestrated-runs.md` for task and phase follow-up rounds across resumes, and add lane and run
      tests covering round-2 follow-up prompts, cleared-session resumes, and clean round-1 resets on the next task.

### Phase 2: Narrow late task and phase findings into follow-ups

Complexity: medium (spans config layering, saved run settings, shared policy splitting, filtered worker feedback,
phase-review checkbox ticking, parallel-lane merging, close-out, and run summary)

Risk: medium (a bug in category filtering or checkbox ticking could drop a correctness bug or block `good-vibes done`,
though policy and whole-run tests exercise every branch)

- [x] Add `implement.blocking_after` (default `2`) and `implement.late_blocking` (default `["Correctness", "Docs"]`) to
      `internal/config/config.go` and `internal/config/defaults.toml` with validation, save them on `RunSettings` in
      `internal/orchestrate/state.go`, and wire `Policy.splitReviewFindings` alongside `Policy.splitFinalFindings` via a
      shared `splitFindings` helper in `internal/orchestrate/policy.go` with config and policy tests.
- [x] Apply `Policy.splitReviewFindings` using cumulative `Cursor.Review.Rounds` in task and phase reviews in
      `internal/orchestrate/lane.go`: move deferred findings to `Cursor.FollowUps`, filter `feedback.md` to blocking
      findings only, tick `## Reviews` boxes for phase reviewers with zero blocking findings on deferred approval, and
      merge lane `FollowUps` into `Run.FollowUps` when parallel groups land in `internal/orchestrate/group.go`, with
      tests for late deferral, blocking correctness/uncategorized findings, resume across `max_rounds`, and parallel
      lane merging.
- [x] Add `Run.AllFollowUps()` in `internal/orchestrate/state.go`, wire it into `internal/orchestrate/closeout.go` and
      `internal/orchestrate/summary.go` so task and phase follow-ups appear in close-out and run summaries alongside
      final-gate follow-ups, update `GLOSSARY.md` (`## Follow-up`) and `docs/concepts/orchestrated-runs.md` to cover
      task and phase late-round narrowing and follow-ups, and add close-out and summary tests.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
