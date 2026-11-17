---
slug: batch-close
run: 20261117-191407-batch-close
outcome: done
generated: 2026-11-17T20:03:33Z
---

# Run summary: batch-close

## Outcome

- Status: done
- Branch: batch-close
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 44m23s
- Cost: $0.99
- Fresh input tokens: 963118
- Cache read tokens: 65927782
- Cache write tokens: 0
- Output tokens: 251802

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 67142702 | $0.99 |

## Phases

### Phase 1: Close several changes at once

Tasks:

- [x] Split `Store.Done` into `PlanDone` and `Apply`, move the CLI's per-slug checks into the plan, add `OrderDone`, and make `good-vibes done` take several slugs: refuse the whole batch up front with every problem named by slug, close in dependency order, and report `cleanupRun` errors without undoing a close; update `docs/reference/commands.md` and `docs/concepts/change-lifecycle.md`

Phase totals: 1 checkpoints, 7m28s, $0.16, 9840208 input / 49816 output / 9696490 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Split `Store.Done` into `PlanDone` and `Apply`, move the CLI's per-slug checks into the plan, add `OrderDone`, and make `good-vibes done` take several slugs: refuse the whole batch up front with every problem named by slug, close in dependency order, and report `cleanupRun` errors without undoing a close; update `docs/reference/commands.md` and `docs/concepts/change-lifecycle.md`

- Split `change.Store.Done` into `PlanDone` (runs every check and renders the ADR, writes nothing) and
  `DonePlan.Apply` (writes the ADR, removes the change folder). `Done` is now plan-then-apply and behaves as before for
  one slug. `PlanDone` collects every reason a change is not ready into one error instead of stopping at the first.
- Added `change.OrderDone(store, slugs)`: a stable topological sort over `depends_on` entries that name another slug in
  the batch, with ties kept in argument order. A repeated slug or a cycle is refused; the cycle error prints its path,
  such as `a -> b -> a`.
- `good-vibes done` takes `cobra.MinimumNArgs(1)` slugs. It plans every change first and, when any problem exists,
  writes nothing, prints one block per change with every reason, then `nothing closed: N of M changes are not ready`.
  A ready batch applies in dependency order, reports `closed:`/`not closed:` when a write fails, and collects
  `cleanupRun` errors so the rest of the batch still closes before exiting non-zero with the list.
- Added `cli.ErrNothingClosed` and taught `main.printError` to exit quietly for it, since the batch already printed its
  report. A single-slug refusal still returns its plain error, with each reason joined by `; `.
- Docs: `docs/reference/commands.md` (regenerated commands table plus the `done` prose) and
  `docs/concepts/change-lifecycle.md` (step 6 and a new "Closing a batch" section), both `updated`.

### Phase 2: Draft the close-out in the run

Tasks:

- [x] Add the draft turn: `implement.closeout.*` and `implement.prompts.closeout` config with defaults and the init template and golden, `CloseoutState` saved at run start, `prompts/closeout.md` with `change.CloseoutGuide`, the step in `complete` before the summary with the tree guard, the `draft: true` marker, folding into the last checkpoint, and the `StepCloseout` label in `runview`; add the **Close-out draft** term to `GLOSSARY.md`
- [x] Make the step safe to leave and resume: soft failure with a saved reason, one repair turn, skip an existing non-draft close-out, resume without a second turn, usage in `CloseoutState` read by the usage rollup and the summary, and a `close-out` line in the summary and `status`
- [x] Make `done` refuse a close-out that still carries `draft: true`, naming the line to delete, with `--force` skipping the check and the message listing the checks it skipped; update `docs/reference/commands.md`
- [x] Docs: describe the draft turn and its keys in `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md`

Phase totals: 4 checkpoints, 26m50s, $0.69, 50843553 input / 162043 output / 50198614 cache read / 0 cache write tokens

Checkpoints: task-2, task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Point people at the right next step

Tasks:

- [x] Replace `landSession.printDone` with `closeHint`, so the landing hint names a command or skill that exists for each close-out state
- [x] Update the `close` skill to hold `change.CloseoutGuide` verbatim and to say what to do with a drafted close-out: review it, fix it, delete `draft: true` once a person agrees. Update the `AGENTS.md` block's close step in `internal/templates/files/agents.md`, refresh the goldens, and run `good-vibes docs lint`

Phase totals: 3 checkpoints, 10m5s, $0.14, 6207139 input / 39943 output / 6032678 cache read / 0 cache write tokens

Checkpoints: task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Replace `landSession.printDone` with `closeHint`, so the landing hint names a command or skill that exists for each close-out state

- `landSession.printDone` now prints `closeHint(dir, slug)`, which reads `changes/<slug>/closeout.md` in the main tree
  after the landing.
- The three states print the design's exact lines: a draft says to read it and delete `draft: true`, a close-out with no
  marker says `good-vibes done <slug>`, and a missing one names the close skill before `done`.
- `TestCloseHintNamesTheNextStep` pins all three lines, and `TestCloseHintNamesThingsThatExist` resolves `done` through
  the command tree and checks `templates.SkillNames()` ships `close`.
- `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` describe the hint and its three cases instead of
  the old `good-vibes close <slug>` command.

### Task 7: Update the `close` skill to hold `change.CloseoutGuide` verbatim and to say what to do with a drafted close-out: review it, fix it, delete `draft: true` once a person agrees. Update the `AGENTS.md` block's close step in `internal/templates/files/agents.md`, refresh the goldens, and run `good-vibes docs lint`

- `internal/change/closeout_guide.md` now has two steps for a drafted file: read every section against the proposal,
  design, and handoffs and fix what is wrong, then delete the `draft: true` line once a person agrees, because `done`
  refuses a draft.
- The close skill still holds `change.CloseoutGuide` verbatim, so both the `close` skill and the run's draft prompt now
  say what to do with a drafted close-out. Both skill copies (`.agents/skills/close/SKILL.md` and
  `internal/templates/files/skills/close/SKILL.md`) carry the new text.
- The `AGENTS.md` block's close step in `internal/templates/files/agents.md` says to write the close-out or read the
  draft a run left, fix it, remove any `draft: true` marker once a person agrees, and then run `good-vibes done <slug>`.
- The root `AGENTS.md` managed block matches the template, and the `agents.md` and close-skill goldens were refreshed.
- `go run ./cmd/good-vibes docs lint` passes, as do `go test ./internal/templates ./internal/change ./internal/orchestrate`.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/living-docs.md — still true: the only change in `internal/docs` is the timing of one fence test, and the doc's fence rules and checks are unchanged. (claude@claude-sonnet-5-5)
- docs/guides/agent-access.md — still true: it describes `guide` output and the `init`-written overview as the same text, which holds because the template and the root `AGENTS.md` block changed together. It only names the close step. (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — still true: it documents fence lint rules and markers, and the test edit changes none of that behavior. (claude@claude-sonnet-5-5)
