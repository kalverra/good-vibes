# Design: Lock passing reviews into binary checks

## Context

Today, task completion and review approval live in separate places with different enforcement:

- **`internal/change`**: `ParseTodo` (`todo.go`) parses `## TODO` checkboxes; `Store.Done` (`done.go`) refuses to close a change while any TODO task is `[ ]` (unless `--force`). `RevertTicks` resets any `## TODO` checkbox an agent tries to tick.
- **`internal/check`**: `Change` (`check.go`) validates proposal and design structure and TODO grammar. Neither `change` nor `check` imports `internal/orchestrate`, keeping storage and check layers independent of run execution.
- **`internal/orchestrate`**: `lane.go` ticks task boxes only after task verify and task reviewers approve, then `reviewPhase` runs phase reviews after phase tasks are already `[x]`, and `finalGate` (`final.go`) runs final verify + final reviewers (`run.Gate.Verdicts`) after all phases are `[x]`.
- **`internal/cli`**: `doneCmd` (`done.go`) refuses if `orchestrate.Store.Unfinished(slug)` finds a running or stopped run, but does not inspect `run.Gate.Stage` or review checkboxes in `design.md`. `commitCmd` (`commit.go`) only prints a warning when `run.Gate.Stage != GateStageApproved`. `implement.Inspect` (`internal/implement/implement.go`) reports `all tasks in "<slug>" are done` purely from `todo.Counts()`, ignoring unapproved reviews.

```mermaid
flowchart LR
  TASKS["design.md ## TODO<br/>all tasks [x]"] --> INSP["implement.Inspect / done"]
  RUN["state.json run.Gate<br/>Stage != approved"] -.->|not recorded in design.md| INSP
  REV["phase / final reviewers"] -->|write verdict file| ORCH["orchestrate"]
  ORCH -->|no checkboxes in design.md| STATE["state.json only"]
```

If a run stops in `reviewPhase` or `finalGate` (or lands without finishing reviews), `design.md` shows 100% checked tasks while `state.json` sits outside git and outside `change` / `check`.

## Approach

### Binary-owned `## Reviews` checkboxes in `design.md`

Introduce an optional `## Reviews` section in `design.md` (placed after `## TODO`, ignored by `ParseTodo`) whose checkboxes are written and ticked **only by the binary**:

```markdown
## Reviews

- [ ] Phase 1 review: opencode:top
- [x] Final review: claude@claude-sonnet-5-5
```

1. **Parser, writer, and tick guard (`internal/change`)**:
   - Add `Reviews` parsing (`ParseReviews(body string) (*Reviews, error)`), `Counts() (done, total int)`, `Next() (ReviewItem, bool)`, and `Validate()` in `internal/change/reviews.go`.
   - If `## Reviews` is absent (for new designs, manual edits, or `--no-reviewers` runs), `ParseReviews` returns an empty `Reviews` (`0/0`) and `Validate` passes.
   - Add helpers for the binary to upsert/sync expected review rows for a scope (`Phase <N> review: <reviewer>` or `Final review: <reviewer>`), set a reviewer's checkbox `[x]` or `[ ]`, and reset a scope's boxes to `[ ]` when a new review round starts or a fix turn runs.
   - Extend `RevertTicks` (or call `RevertReviewTicks` in the same `afterTurn` / `checkReviewTree` guard) so any worker or reviewer edit that adds, removes, or ticks `## Reviews` checkboxes is reverted before verification.
2. **Orchestrator integration (`internal/orchestrate`)**:
   - **Seeding and resetting**:
     - Under `phase` cadence with reviewers, when a phase begins `reviewPhase` (or before its first review round), sync `Phase <N> review: <reviewer>` boxes as `[ ]`. If issues trigger a fix turn, keep/reset them to `[ ]`.
     - Under `final` gate with reviewers (`beginFinalGate`, `selectFinalRoles`, and `finalReviewStep`), sync `Final review: <reviewer>` boxes to match `run.Final.Reviewers`. Whenever `GateStageFix` runs or `finalReviewStep` starts a new review round, ensure all `Final review:` boxes start as `[ ]`.
   - **Ticking on approval**:
     - When `reviewPhase` or `finalReviewStep` collects verdicts (`[]Verdict`), for each reviewer whose `Verdict.Approved` is true (and for `finalReviewStep` when no high-level doc guard issues remain, or tick per approved reviewer and only mark `GateStageApproved` when all reviewers approved and guard issues are empty), the binary ticks that reviewer's checkbox `[x]` in `design.md`.
     - Wait: if reviewer A approves and reviewer B requests changes in round 1, ticking A `[x]` and leaving B `[ ]` makes it immediately visible which reviewer passed and which blocked; then after the fix round runs (`GateStageFix` / `phaseFixTurn`), both boxes reset to `[ ]` because the code changed and both must re-approve!
   - **Folding into git**:
     - When `reviewPhase` approves, the next checkpoint (or handoff/phase commit) captures `design.md`. When `approveFinalGate` writes/updates the `final` checkpoint (or folds `design.md` alongside `summary.md` via `foldSummary`), the ticked `## Reviews` checkboxes land on the run branch.
   - **Prompt trimming (`internal/orchestrate/prompt.go`)**:
     - Strip `## Reviews` alongside `## TODO` when inlining `design.md` into worker/reviewer prompts so prompt budgets stay lean.

```mermaid
stateDiagram-v2
  [*] --> Unseeded: design created
  Unseeded --> Open: run enters phase review or final gate (boxes [ ])
  Open --> Partial: some reviewers approve ([x]), others request changes ([ ])
  Partial --> Open: fix round changes code (reset scope boxes to [ ])
  Open --> Passed: every reviewer approves in same round (all [x])
  Partial --> Passed: n/a (must re-verify after fix)
```

### Enforcement across `done`, `check`, `implement`, and `status`

```mermaid
flowchart TD
  DESIGN["design.md: TODO + Reviews"] --> DONE["change.Store.Done"]
  RUN["state.json: Latest run"] --> CLIDONE["cli.doneCmd"]
  DESIGN --> CHECK["check.Change"]
  DESIGN --> INSP["implement.Inspect"]

  DONE -->|open review box & !force| REFUSE1["refuse: N of M reviews passed"]
  CLIDONE -->|run.Gate != approved & !force| REFUSE2["refuse: final gate not approved"]
  INSP -->|tasks done, open review box| REFUSE3["refuse: open reviews remain"]
  CHECK -->|malformed ## Reviews| ERR["check error"]
  CHECK -->|status == done & open review| ERR
  CHECK -->|tasks done & open review| WARN["check warning"]
```

1. **`change.Store.Done` and `cli.doneCmd` (`internal/change`, `internal/cli/done.go`)**:
   - `Store.Done` parses `## Reviews`. When `done < total` and `!opts.Force`, it refuses with an error naming the counts and the next unchecked review item (`change "<slug>" has %d of %d reviews passed; next: %s; pass reviews or use --force`).
   - `cli.doneCmd` (when `!force`), in addition to `Unfinished`, checks `orchestrate.Store.Latest(slug)`: if a run exists and has `run.Gate != nil && run.Gate.Stage != orchestrate.GateStageApproved`, it refuses with a message pointing to `good-vibes implement <slug> --run <id>`.
2. **`check.Change` (`internal/check/check.go`)**:
   - Validate `## Reviews` syntax whenever the section exists (non-empty lines must be `- [ ] ...` or `- [x] ...`).
   - If `proposal.Meta.Status == change.StatusDone` and any `## TODO` or `## Reviews` box is `[ ]`, emit an `Error` finding.
   - If all `## TODO` tasks are `[x]` and `## Reviews` has `[ ]` boxes (while still `implementing`), emit a `Warn` finding naming the open review count so `verify` gates during a run do not fail prematurely while `good-vibes check` still surfaces unapproved reviews.
3. **`implement.Inspect` (`internal/implement/implement.go`)**:
   - When `todo.Next()` is `!ok`, check `reviews.Next()`: if an unchecked review exists, do NOT tell the user `all tasks in "<slug>" are done; run good-vibes done <slug>`. Instead, return an error explaining that reviews are still open (naming the next open review and suggesting `--resume` or completing the review).
4. **`status` / `runview` (`internal/change`, `internal/cli/change_cmds.go`, `internal/runview`)**:
   - Expose review counts (`ReviewsDone`, `ReviewsTotal`) when `## Reviews` is present, and show `reviews D/T` or `gate: unapproved` in status output when reviews are open.

### Rejected alternatives

- **Checking only `state.json` without `design.md` checkboxes**: `.good-vibes/runs/` is untracked and local to one checkout, and `internal/change` / `internal/check` do not import `internal/orchestrate`. Keeping binary-owned checkboxes in `design.md` travels with the branch and lets `change`, `check`, and `implement` enforce passing reviews directly.
- **Letting reviewer agents edit `design.md` directly**: Violates the core invariant that only the binary ticks checkboxes (`RevertTicks`), and risks reviewers corrupting `design.md` or approving without a valid verdict file.
- **Requiring `## Reviews` at `good-vibes design` time**: Reviewer lineups are chosen at `implement` time (and may be `--no-reviewers` or interactive single-session), so `## Reviews` must be seeded dynamically by the binary when reviews apply.

## Verification

- Unit tests in `internal/change`: `ParseReviews`, `Validate`, binary sync/tick/reset helpers, `RevertTicks` reverting agent-edited review boxes, and `Store.Done` refusing open review boxes (unless `--force`).
- Unit tests in `internal/check`: malformed `## Reviews` errors, `status: done` with open review errors, and `all tasks done` with open review warnings (not failing `verify` runs).
- Unit tests in `internal/implement`: `Inspect` refuses to recommend `good-vibes done` when `## Reviews` has open boxes.
- Integration tests in `internal/orchestrate`:
  - `phase` cadence seeds phase review boxes, ticks approved reviewers, resets on fix rounds, and leaves `[ ]` if `max_rounds` stops the phase.
  - `change` cadence / final gate seeds `Final review:` boxes, leaves `[ ]` on rejection or `max_rounds` stop, resets on fix rounds, ticks `[x]` on approval, and folds `design.md` into the branch checkpoint.
  - Worker/reviewer attempts to tick `## Reviews` are reverted by `afterTurn`.
- CLI tests in `internal/cli`: `done` refuses when `## Reviews` has `[ ]` or `run.Gate.Stage != approved` (and succeeds with `--force`).
- Run `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint`.

## Risks

- **Breaking `finalVerify` checks that run `good-vibes check`**: Mitigated by emitting a `Warn` (not `Error`) when `## Reviews` is `[ ]` during `implementing`, and only failing `check` on malformed syntax or `status: done`.
- **Reviewer lineup changes mid-run or on resume**: Syncing `Final review:` boxes in `selectFinalRoles` and `finalReviewStep` drops stale reviewer lines from an earlier lineup so renamed/replaced reviewers cannot leave permanent orphan `[ ]` boxes.
- **Existing changes or `--no-reviewers` runs**: When `## Reviews` is absent or empty, `ParseReviews` returns `0/0` and does not block `done` unless an unapproved `run.Gate` exists in `state.json`.
- **Re-folding `design.md` at final gate approval**: `approveFinalGate` must ensure the ticked `design.md` is committed/folded into the `final` (or last) checkpoint so landing onto `main` carries the `[x]` review boxes, not stale `[ ]` boxes.

## TODO

Effort: medium (adds a binary-owned review checklist section across `change`, `check`, `implement`, `orchestrate`, and `cli`, requiring careful handling of fix-round resets, lineup changes, checkpoint folding, and backwards compatibility for unreviewed/manual changes)

### Phase 1: Review checklist grammar, guards, and `done`/`check`/`implement` enforcement

- [x] Add `## Reviews` parsing, sync/tick/reset helpers, and `RevertTicks` protection in `internal/change`, and enforce passing review checkboxes in `change.Store.Done` (with `--force` bypass) and unit tests.
- [x] Enforce review checklist validation in `internal/check` (syntax errors, `status: done` errors, open-review warnings), block `implement.Inspect` from advising `good-vibes done` while reviews are open, and enforce `run.Gate.Stage == GateStageApproved` in `cli.doneCmd`, with tests.

### Phase 2: Orchestrator review checkbox lifecycle and docs

- [x] Seed, reset across fix rounds, tick per approved reviewer, and protect `## Reviews` checkboxes during `reviewPhase` and `finalGate` in `internal/orchestrate` (including prompt stripping and folding ticked `design.md` into the branch checkpoint), with orchestrator end-to-end tests.
- [ ] Expose review counts in `good-vibes status` / `runview` when `## Reviews` is present and update `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, and `docs/reference/commands.md`.
