# Phase 2: Phase 2: Draft the close-out in the run

## Done

### Task 2: Add the draft turn: `implement.closeout.*` and `implement.prompts.closeout` config with defaults and the init template and golden, `CloseoutState` saved at run start, `prompts/closeout.md` with `change.CloseoutGuide`, the step in `complete` before the summary with the tree guard, the `draft: true` marker, folding into the last checkpoint, and the `StepCloseout` label in `runview`; add the **Close-out draft** term to `GLOSSARY.md`

- Added `implement.closeout.draft` (default `true`) and `implement.closeout.worker`, plus `implement.prompts.closeout`,
  to the config schema, embedded defaults, init config template, and its golden. Regenerated
  `docs/reference/config.md` so the generated key table stays current.
- Added `CloseoutState` (`Worker`, `Status`, `Reason`, `Usage`) to the run record. A new run resolves the turn's worker
  at start (config, then the final gate's worker, then the last phase's) and saves it as `pending`. A resume keeps the
  saved state, and a run with no field never drafts.
- Added `internal/change/closeout_guide.md`, embedded as `change.CloseoutGuide`. The close skill contains it today, and
  a test fails if that drifts.
- Added `internal/orchestrate/prompts/closeout.md` (overridable with `implement.prompts.closeout`). It carries the
  proposal, trimmed design, every phase handoff, the final reviewers' `Intent`/`Good` notes, the output path, and the
  guide.
- `complete` now runs `draftCloseout` between `finalGate` and `writeRunSummary`. The turn switches to a one-worker
  lineup, starts a fresh session, writes `changes/<slug>/closeout.md` with `draft: true`, keeps that file while undoing
  any other tree edit, validates the four sections, folds the file into the last checkpoint, and saves `drafted`.
  `StepCloseout` is the step and `runview` treats it like the final turns (it marks no task).

### Task 3: Make the step safe to leave and resume: soft failure with a saved reason, one repair turn, skip an existing non-draft close-out, resume without a second turn, usage in `CloseoutState` read by the usage rollup and the summary, and a `close-out` line in the summary and `status`

- The draft turn is now a soft step. `draftCloseout` marks `CloseoutState` failed with a saved reason for a turn error,
  a per-call timeout, a file the turn never wrote, and a file that stays invalid after the repair turn; the run still
  finishes `done`. A blocked turn still stops the run, and a canceled run still stops through `stopContext`.
- One repair turn runs in the same session when the draft has missing or empty sections, with the problems listed in
  its prompt. A turn error or a missing file gets no repair: that is the design's flow chart, where only the section
  check loops back.
- The turn's spend is added to `CloseoutState.Usage` before any stop or failure returns, so the stop path keeps it.
  `RunScope` adds that field and no phase, lane, or task scope does, so the summary's totals and per-model rows and every
  view that reads the rollup count it once.
- `CloseoutLine` renders `drafted`, `pending`, or `not drafted (<reason>)`. The run summary prints it as
  `- Close-out: <line>` in Outcome, and `status <slug>` prints `close-out: <line>` after the gate stage.
- Resume behavior is pinned by tests: a stopped run with `pending` drafts again (a blocked turn settles instead), and a
  stopped run with `drafted`, `failed`, or no saved field starts no turn.

### Task 4: Make `done` refuse a close-out that still carries `draft: true`, naming the line to delete, with `--force` skipping the check and the message listing the checks it skipped; update `docs/reference/commands.md`

- `PlanDone` refuses a `closeout.md` that still carries `draft: true` with
  `closeout.md is still a draft: read it, delete "draft: true", then close, or pass --force`. The check appends to the
  problem list beside `closeoutSections`, so a batch names it per slug and a change with other problems reports all of
  them.
- `--force` skips the draft check, as it skips the task, review, missing-close-out, final-gate, and existing-ADR
  checks. A forced close prints one `forced: skipped ...` line before the first close, naming each check it bypassed.
  The unfinished-run check and the ADR id clash still run.
- The ADR still contains no front matter from a draft, because the renderer reads sections only.
- `docs/reference/commands.md`, the `done` help text, and the `--force` flag description now describe the draft
  refusal and the notice.
- Tests: `TestDoneRefusesDraftCloseout` in `internal/change` and `internal/cli`, plus
  `TestPlanDoneNamesADraftBesideOtherProblems` for the accumulated-reason path.

### Task 5: Docs: describe the draft turn and its keys in `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md`

- Added `## Close-out draft` to `docs/concepts/orchestrated-runs.md`, covering when the turn runs, the worker fallback,
  the prompt inputs, the `draft: true` marker and `done` refusal, the tree guard, folding into the last checkpoint,
  soft failure and repair, blocked turns, resume states, and where the spend lands.
- Added the `Close-out` line to the Run summary section and named the draft spend in the Totals bullet; `status` now
  mentions the close-out state.
- Added `### Close-out draft` to `docs/reference/config.md` with the `implement.closeout.*` and
  `implement.prompts.closeout` keys, defaults, template fields, and failure behavior, linked to the concept section.

## Deviations

### Task 2

- The step also keeps an existing non-draft `closeout.md` and replaces a leftover draft. That behavior is in the
  design's marker section and the phase's verification list, and it belongs to the file's marker semantics, so it landed
  here rather than being re-implemented next turn.
- Failure handling is still the plain error path: a turn error stops the run, and a missing or invalid file returns an
  error. The soft `failed` state, repair turn, rollup, summary line, and `done` refusal are left to the next tasks. The
  state type already carries `Status`/`Reason`/`Usage`, so those tasks do not need a schema change.
- The worker falls back to the last phase's worker when the run has no final gate (no final verify and no final
  reviewers), since there is no final worker to inherit.

### Task 3

- A failed draft's tree is reset to the pre-turn snapshot, so no half-written `closeout.md` survives and the "not
  drafted" line is literally true. The design only described the guard for a successful turn. The same reset drops any
  other edit a failed turn made.
- `lane.endPhase` no longer clears a `Pending: worker` marker when the saved step is `StepCloseout`. Without it, a run
  with no final gate resumes through the phase end and forgets the blocked close-out turn, so the design's
  resume-settles-the-turn promise could not hold for those runs. A stopped handoff turn still clears as before.
- The `status` line reads `orchestrate.CloseoutLine` from the run record instead of a new `runview` field. Status already
  holds the run, and the helper keeps the summary and status from drifting.
- The test fake now streams its usage before a turn can fail or block, so a failed or blocked turn can report spend like
  a real harness does. No existing test combined `usage` with a failure or a block.

### Task 4

- The design named the force message only under Risks, with no form. The task asks for it, so the message is one fixed
  line per command that lists every check `--force` bypasses, not only the ones that would have failed. The approach
  section now records the wording and that the unfinished-run and ADR-id checks are never skipped.

### Task 5

- `docs/reference/config.md` was already 13 written lines over its 760-line budget after the new section, so its
  `budget.max_lines` rose to 800 and the reason now names the close-out draft keys. The doc still has no second home for
  the key tables, so splitting it would break the anchors the reason protects.

## Open issues

### Task 2

- `draftCloseout` records usage after `workerAttempt` returns, but a turn error saves the stopped run inside `runWorker`
  before that add. On a stop mid-turn the first turn's spend is lost to the rollup. The resume task should close the
  window on the stop path, as the design's resume risk says.

### Task 3

- The repair prompt is plain text inside `closeout.go`, not part of `prompts/closeout.md`, so
  `implement.prompts.closeout` does not change its wording. It only restates the section contract the binary enforces,
  but a person who rewrites the draft template should know the repair turn speaks in the binary's voice.
- On a blocked resume the lane's session map may be empty, because the closeout lineup has fewer reviewers than the last
  phase and `resolveRoles` clears sessions when the agents differ. Herdr drives the continuation from `ResumePending`,
  which is what a blocked turn is, so the real path works; a headless adapter has no session to continue, but a headless
  run cannot block either.
- A draft that fails leaves the worktree clean but keeps the checkpoint from the phase handoff, so the run still lands
  its code and summary. Nothing marks the change as needing a manual close-out beyond the summary and `status` line.

### Task 4

- The forced notice lists the skipped checks even when a listed check would have passed, because it reports what
  `--force` bypassed, not what would have failed. That keeps `PlanDone` from having to run every check twice.
- No test pins the `done` help text or the flag description; only `docs/reference/commands.md` is checked by docs lint.
- `docs/concepts/change-lifecycle.md` still describes `done`'s close-out refusal without the draft marker. The docs
  task owns the concept docs, so this task left it alone.

### Task 5

- `docs/concepts/change-lifecycle.md` still describes `done`'s close-out refusal without the draft marker, as task 4's
  note recorded. This task named only the config reference and orchestrated-runs concept, so it left that doc alone.
- No test reads this prose; only `good-vibes docs lint` checks it. The close-out behavior is pinned by the orchestrate
  and CLI tests from tasks 2–4.

## Next-phase notes

### Task 2

- `CloseoutState` is already saved at run start with `pending`; the resume task should treat `pending` as resumable, set
  `failed` with `Reason` for turn errors/timeouts/missing files, and add one repair turn in the same session before
  failing. `CloseoutState.Usage` is the home for the rollup's run-only spend.
- `change.CloseoutIsDraft` and `change.CloseoutSections` are the parsers for the marker and the four sections. The `done`
  refusal belongs beside `closeoutSections` in `PlanDone`, joined to the accumulated problems.
- `TestRunDraftsCloseout` covers the happy path, fold, marker, prompt data, and saved usage.
  `TestRunCloseoutGuardKeepsOnlyTheDraft` covers the tree guard, `TestRunCloseoutWorkerInheritsFinalGate` covers the
  worker fallback, and `TestCloseoutPromptNamesEveryPhase` pins the handoff sections. The fake harness writes a valid
  draft when `StepCloseout` runs; `newRunProjectWithDesign` turns drafting off for unrelated loop tests.
- The `close` skill still has its own copy of the guide text; the skill task changes the wording, so keep
  `change.CloseoutGuide` a verbatim substring when editing it.

### Task 3

- `CloseoutLine` is the one formatter: the next task's `done` refusal should name the marker line itself
  (`closeout.md is still a draft: read it, delete "draft: true", then close, or pass --force`) and join the problem list
  inside `PlanDone`, beside `closeoutSections`.
- `TestRunCloseoutTurnErrorFailsSoft`, `TestRunCloseoutMissingFileFailsSoft`, `TestRunCloseoutRepairsOnce`,
  `TestRunCloseoutInvalidTwiceFailsSoft`, `TestRunCloseoutBlockedTurnResumesTheSameTurn`,
  `TestRunCloseoutResumeSkipsADraftedCloseout`, `TestRunCloseoutResumeSkipsAFailedDraft`, and
  `TestRunResumeWithoutCloseoutStateDoesNotDraft` cover this task. `TestStatusShowsTheCloseoutState` in
  `internal/cli` pins the status line.
- The docs task still owns `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`. The Run summary section
  has no close-out bullet yet, and there is no section describing the draft step, its soft failure, or its repair turn.
- `TestRunDraftsCloseout` now asserts the rollup split (task and phase do not carry the draft, the run does) and the
  summary's per-model row, so a change to `RunScope` or the summary table breaks it on purpose.

### Task 4

- Phase 3 is untouched: `landSession.printDone` still prints `next: good-vibes close <slug>`, and `closeHint` does not
  exist yet. It should reuse `change.CloseoutFile` and `CloseoutIsDraft`.
- The close-out draft step still has no prose in `docs/concepts/orchestrated-runs.md`, and the Run summary section has
  no close-out bullet. The docs task owns both, plus `docs/reference/config.md`.
- `CloseoutLine` in `internal/orchestrate` remains the one formatter for the summary and `status`; this task added no
  run-side fields.

### Task 5

- Phase 3 changes the landing hint in `landSession.printDone` and the close skill. The close-out concept section now
  explains the marker and `done` refusal, but it does not describe the landing hint; update `docs/reference/commands.md`
  or `docs/concepts/orchestrated-runs.md` if the hint wording lands there.
- The new concept section is the place to link a future close-out detail, such as a status or dashboard field, so the
  config reference stays a table of keys.
- The close skill's text must still contain `change.CloseoutGuide` verbatim; this task changed no skill or golden.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/change/closeout.go`
- `internal/change/closeout_guide.md`
- `internal/change/closeout_test.go`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/done.go`
- `internal/cli/implement_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gitx/worktree.go`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompts/closeout.md`
- `internal/orchestrate/rollup.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/step.go`
- `internal/orchestrate/summary.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/templates/files/config.toml`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/golden/config.toml`

## Run log

- Mode: 
- Checkpoints: task-2, task-3, task-4, task-5
- Verify: verify passed: docs 400ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
