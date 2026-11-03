# Design: Phase-level review cadence and vertical task scoping

## Context

This design assumes `implement-profiles` has landed. Run settings are plain `[implement]` keys with embedded defaults,
and a profile is a config layer that can set the same keys. Nothing in the loop reads a profile name.

The orchestrator loop lives in `internal/orchestrate/`:

- `run.go`: `loop()` steps through `r.task()` for each task and `r.endPhase()` at phase boundaries. `endPhase()` runs
  the handoff turn and the optional handoff review.
- `run.go`: `r.task()` runs the worker, calls `r.runVerify()`, and calls `r.review()` when verify passes. A
  `Docs: none (...)` task is approved without any turn.
- `session.go`: `review()` runs every reviewer in parallel against `worktree.DiffSince(base)`, where `base` is the last
  task checkpoint. `runVerify()` writes `verify-r%d.log`, which later tasks in the same round overwrite.
- `session.go`: `reviewerSessionKey` and `clearTaskReviewerSessions` scope reviewer conversations by
  `implement.reviewer_session`.
- `prompt.go`: `renderWorker()` lists the worker's rules.
- `internal/config/config.go`: `ImplementConfig` and `ProfileConfig` hold the run settings; `defaults.toml` sets
  `max_rounds = 3`.
- `internal/change/todo.go`: the TODO parser requires every phase to have a `Docs:` task.
- `.agents/skills/design/SKILL.md` and `internal/templates/files/skills/design/SKILL.md`: tell design agents to write
  one-file tasks and a `Docs:` task per phase, which produces horizontal task splits.

Invariants: the binary owns checkboxes, checkpoints, and worktree integrity. Verify runs after every worker turn. The
loop has one shape; settings change values, not steps.

## Approach

### 1. `implement.review_cadence`

Add `ReviewCadence string` with `toml:"review_cadence"` to both `ImplementConfig` and `ProfileConfig`. Values are
`"phase"` (default) and `"task"`. Validation rejects anything else, for the base key and for every profile. Lower the
`max_rounds` default in `defaults.toml` from 3 to 2. Save `review_cadence` in `Run.Settings` so a resume keeps the
cadence the run started with.

The loop keeps the same steps for both values. Cadence picks two things: when the review step runs, and which checkpoint
its diff starts from.

| Cadence | Review runs | Diff base | Blocker goes back to |
|---|---|---|---|
| `task` | after each task's verify | last task checkpoint | the task |
| `phase` | once, after the last task and before the handoff turn | phase start checkpoint | the phase |

With `phase`:

1. `r.task()` approves the task once verify passes: it ticks the box and writes the task checkpoint. No reviewer turn.
2. `r.endPhase()` calls `r.reviewPhase(ctx, phase)` before the handoff turn. The reviewer prompt gets the phase's tasks,
   the diff since the phase start checkpoint, and the last verify output. It reviews the phase against `design.md`.
3. A blocker starts a phase fix round. The worker gets a fix prompt with the findings and the phase task list, verify
   runs, and the phase review runs again. Rounds count against `max_rounds`. The fix lands as one more checkpoint on top
   of the last task's.
4. Reaching `max_rounds` stops the run. `Run` records the pending phase review (`Run.PhaseReview bool`) so a resume goes
   straight back to the fix turn with the last findings, instead of re-running a task.

Phase review shares `review()`'s reviewer plumbing. `review()` takes the diff base and a prompt kind as arguments
instead of reading the task checkpoint itself. The reviewer template gets one new field, `.Scope` (`task` or `phase`),
so a custom template can tell the two apart. With `phase` cadence there is one reviewer conversation per phase, whatever
`reviewer_session` says, because there is one review per phase.

Rejected: running phase review inside the handoff review. The handoff review checks the written handoff, not the code,
and it is optional. Mixing them would make a code blocker look like a handoff problem.

### 2. Trivial-diff skip

Add `shouldSkipReview(diff string) bool` in `session.go`, called by the review step for both cadences. It returns true
when verify passed and every changed path is a test file (`*_test.go`, or under `test/`), a doc (under `docs.root`), or
a change document under the change folder. The change folder counts because approving a task ticks its design there, so
a tests-and-docs-only phase would otherwise never skip. The step then approves with no reviewer turn and logs
`review skipped: tests and docs only`. The dashboard shows the skip as a review event so the count of skipped reviews
stays visible.

### 3. Worker prompt and verify logs

1. `renderWorker()` adds a rule:

   ```markdown
   - Run only the package tests you touch while iterating, for example `go test ./internal/tui/`. Do not run
     `go test ./...` or pass `-count=1`; the binary runs full verify after you finish.
   ```

2. `runVerify()` names its log by step: `verify-p<phase>-t<task>-r<round>.log` for a task, and
   `verify-p<phase>-review-r<round>.log` for a phase fix round. No step overwrites another.

### 4. Vertical task scoping

1. `internal/change/todo.go` stops requiring a `Docs:` task. A `Docs:` task is still valid, and `Docs: none (...)` is
   still approved without a turn.
2. Both copies of the design skill say: 1–3 vertical tasks per phase; each task ships a working slice with its tests; no
   standalone "add tests" tasks; doc updates go in the task that changes the behavior, or in one `Docs:` task when they
   span the phase; no `Docs: none` placeholders.

## Verification

`go test ./... && golangci-lint run ./... && good-vibes docs lint`, plus:

- Phase cadence: a three-task phase runs three worker turns, three verifies, and one review over the whole phase diff. A
  phase review blocker produces one fix turn, one verify, and one more review, then the handoff.
- Phase review stop and resume: a phase that hits `max_rounds` stops with `PhaseReview` set; resume runs the fix turn
  with the saved findings and does not repeat any task.
- Task cadence: a profile with `review_cadence = "task"` reviews each task against its own diff, as before.
- Skip: a test-only or docs-only diff gets no reviewer turn in either cadence; a diff with one code file gets a review.
- Defaults: with no profile, `config show --origin` reports `review_cadence = "phase"` and `max_rounds = 2` from the
  embedded defaults.
- Logs: two tasks in the same round leave two verify logs.
- TODO: a phase with no `Docs:` task parses and `good-vibes design` accepts it.

## Risks

- **Phase rework scope.** A phase blocker can span files from several tasks. The fix prompt carries the full findings
  and the phase task list, and the skill keeps phases to 1–3 vertical tasks.
- **Later tasks build on a flawed early task.** Phase cadence finds the flaw after the whole phase. Small vertical
  phases limit the cost; a person who wants earlier review sets `task`.
- **Weak tests skip review.** A test-only diff with poor assertions passes without review. Verify still runs, the next
  phase review sees the code under test, and a person reviews the PR.
- **Doc changes skip review.** A wrong doc edit or change-note edit can land unreviewed. `good-vibes docs lint` still
  runs in verify, and the close-out review reads the docs.

## TODO

### Phase 1: Review cadence setting and phase review

- [x] Add `review_cadence` to `ImplementConfig`, `ProfileConfig`, `defaults.toml`, validation, and `Run.Settings`, and
  lower the `max_rounds` default to 2, with config tests
- [x] Generalize `review()` over its diff base and add `.Scope` to the reviewer prompt fields and templates
- [x] Add phase review, phase fix rounds, and `Run.PhaseReview` resume to `run.go`, skipping per-task review under
  `phase` cadence, with loop tests for both cadences and a stopped phase review
- [x] Docs: describe review cadence in `docs/concepts/orchestrated-runs.md` and the new key and default in
  `docs/reference/config.md`

### Phase 2: Trivial-diff review skip

- [x] Add `shouldSkipReview` to the review step for both cadences, show skips on the dashboard, and test test-only,
  docs-only, and mixed diffs
- [x] Docs: describe the skip rule in `docs/concepts/orchestrated-runs.md`

### Phase 3: Worker test rule and verify log names

- [x] Add the targeted-test rule to `renderWorker()` and name verify logs by phase, task, and round, with prompt and
  log-name tests
- [x] Docs: list the verify log names in the "Stopping and observing" section of `docs/concepts/orchestrated-runs.md`

### Phase 4: Vertical task scoping

- [x] Make the `Docs:` task optional in `internal/change/todo.go`, with parser tests for phases with and without one
- [x] Update `.agents/skills/design/SKILL.md` and `internal/templates/files/skills/design/SKILL.md` for vertical tasks,
  and refresh the template golden tests
- [x] Docs: update the TODO rules in `docs/concepts/change-lifecycle.md`
