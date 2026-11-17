# Design: Draft close-outs during the run and close changes together

## Context

Two separate seams carry this change.

**The run's end.** `runner.complete` in `internal/orchestrate/run.go` is a straight line: `beginFinalGate`,
`selectFinalRoles`, `finalGate`, `writeRunSummary`, `finish`. `writeRunSummary` writes `summary.md` into the run
worktree's change folder, then `foldSummary` re-snapshots the last checkpoint so the file reaches the branch. A run
resumes by re-entering `complete`, so every step must be safe to run again. Agent turns go through `lane.runWorker`:
`beginTask` opens a usage window, the turn runs with `harness.Step{Kind: ...}`, and `closeWindow` returns the spend.
`Run.Final` (a `FinalLineup`) and `Run.Settings` are resolved at run start and saved, so a resume does not read changed
config. A task checkpoint carries usage, and `CommitPlans` turns checkpoints into commits, with special handling for the
`final` checkpoint, so adding a checkpoint kind changes landing.

**`done`.** `change.Store.Done` loads the change, checks it, renders the ADR, writes it, and removes the folder, in that
order, so everything that can fail is checked before the first write. `cli.doneCmd` adds the unfinished-run check, the
ADR path, and the ADR id clash scan, and takes exactly one slug. `change.Dependencies` already resolves `depends_on`
lists against active changes and ADRs. The close-out's four sections and their parser live in
`internal/change/closeout.go`; `landSession.printDone` prints `next: good-vibes close <slug>`, a command that does not
exist.

```mermaid
flowchart LR
  FG[finalGate] --> WS[writeRunSummary<br/>write + foldSummary]
  WS --> FIN[finish: status done]
  FIN --> LAND[land]
  LAND --> HINT[printDone: next close slug]
  HINT -.->|a skill, not a command| SK[close skill session]
  SK --> CO[closeout.md]
  CO --> DONE[done one slug:<br/>Store.Done]
```

## Approach

### The draft turn

One new step in `complete`, between the final gate and the summary:

```mermaid
flowchart TD
  FG[finalGate approved] --> Q{closeout state?}
  Q -->|nil: draft off, or old run| SUM[writeRunSummary]
  Q -->|drafted or failed| SUM
  Q -->|pending| EX{non-draft closeout.md<br/>already in the change folder?}
  EX -->|yes| SKIP[mark drafted, keep the person's file] --> SUM
  EX -->|no| T[draft turn with the closeout worker]
  T --> V{sections valid?}
  V -->|yes| FOLD[fold into last checkpoint, mark drafted]
  V -->|no, first try| R[repair turn: same session, problems listed] --> V
  V -->|no, second try| FAIL[mark failed with reason]
  T -->|turn error or timeout| FAIL
  T -->|blocked| STOP[stop the run, resume continues the turn]
  FOLD --> SUM
  FAIL --> SUM
  SUM --> FIN[finish]
```

The turn goes before the summary, not after, so the summary's totals include its spend and the prompt does not need
`summary.md`. The prompt gets what the summary would add that the close-out wants, the final reviewers' `Intent` and
`Good` notes, as data.

**The agent.** `implement.closeout.worker` names a role, spelled like any other. Empty uses the final gate's worker. It
is resolved at run start and saved in the run record, so a resume keeps the same agent. The turn is a fresh
conversation: the lane switches to a one-worker lineup (`MaxRounds: 1`, no reviewers) with `useFinalRoles`, which clears
the last phase's sessions as the final gate does.

**State.** A new saved field on `Run`:

```go
// CloseoutState is the draft turn's saved position. A nil pointer means the run
// does not draft: config turned it off, or the run predates the field.
type CloseoutState struct {
    Worker Role   `json:"worker"`
    Status string `json:"status"`           // "pending", "drafted", or "failed"
    Reason string `json:"reason,omitempty"` // why it failed
    Usage  Usage  `json:"usage"`            // spend of every draft turn
}
```

`Status` makes `complete` idempotent. A crash or stop during the turn leaves `pending`, so the resume drafts again from
a fresh session. Once `drafted` or `failed`, a resume skips the step, so a failed draft does not retry forever and a
good one is never rewritten.

**Sandbox.** The turn runs with the worker's permissions and may write anything, so the binary guards the tree the way
`checkReviewTree` does for reviewers. It snapshots the worktree tree before the turn. After it, if the tree differs in
any path except `changes/<slug>/closeout.md`, it keeps that file's content, resets the tree to the snapshot with
`worktree.ResetToTree`, rewrites the file, and reports a warning. `lane.afterTurn` also runs, so a ticked box or a moved
branch is undone the same as after any worker turn.

**Folding.** The draft is written to `changes/<slug>/closeout.md` in the worktree, then `foldSummary`'s mechanism
re-snapshots the last checkpoint so the file lands with the branch. A draft is not a task, so it gets no checkpoint and
`CommitPlans` is unchanged. A run with no checkpoints has nothing to fold into, exactly as `summary.md` today.

**Usage.** The draft turn's spend goes into `CloseoutState.Usage`, not a checkpoint. The usage rollup adds it to the run
scope and to no phase, lane, or task scope, and the summary's totals and per-model rows read it from there. The usage
rollup is the one place the rule lives, so status, the feed, and the dashboard stay consistent.

**Failure policy.** The code is done and approved by this point, so a draft problem never fails the run. A turn error, a
timeout, a file that is missing, and a file that stays invalid after one repair turn all mark `failed` with a reason and
let the run finish `done`. The summary and `status` say `close-out: not drafted (<reason>)`, and the `close` skill still
works. `Blocked` is the exception: a hosted turn waiting for a person stops the run through the same `stopBlocked` path
as any worker turn, and the resume continues it.

### The draft file and its marker

The prompt is `internal/orchestrate/prompts/closeout.md`, rendered like the other prompts and replaceable with
`implement.prompts.closeout`. It carries the proposal, the trimmed design, every phase handoff, the final reviewers'
notes, and the output path, and it states the close-out contract. That contract exists today in the `close` skill, so
the rules would live in two places. They live in one: `internal/change/closeout_guide.md`, embedded and exported as
`change.CloseoutGuide`. The prompt renders it as `.Guide`, and a test fails unless the embedded `close` skill contains
it verbatim.

The draft starts with front matter:

```markdown
---
draft: true
---

# Close-out
```

`done` is where review is enforced, because the proposal's non-goal says a person reads every close-out first. A
close-out with `draft: true` is refused with
`closeout.md is still a draft: read it, delete "draft: true", then close, or pass --force`. Deleting the line is the
person's recorded review. A close-out without the marker, such as one the `close` skill wrote today, behaves as before.
The ADR renderer reads sections only, so the front matter never reaches the ADR. `--force` skips the check, as it skips
the task and close-out checks. A forced close prints the checks it bypassed: the unfinished-task, open-review,
missing-close-out, draft-close-out, final-gate, and existing-ADR checks. The unfinished-run check and the ADR id clash
still run, because they protect the repo rather than the change's readiness.

A close-out that exists without the marker when the step starts is a person's work: the step skips it and marks
`drafted`. A leftover draft from an earlier run is replaced.

### Batch `done`

```mermaid
flowchart TD
  A[done a b c] --> P[plan each slug<br/>no writes]
  P --> O[order by depends_on<br/>within the batch]
  O --> OK{every plan ok?}
  OK -->|no| R[print every problem, by slug<br/>exit non-zero, write nothing]
  OK -->|yes| L[apply in order]
  L --> W[write ADR, remove folder]
  W --> C[cleanupRun: worktree, lanes, refs, branch]
  C -->|error| N[note it, keep going]
  C -->|ok| NEXT[next slug]
  N --> NEXT
  W -->|write error| ST[stop; report closed and not closed]
```

`Store.Done` splits into two steps that share the checks it has today:

```go
// PlanDone runs every check and renders the ADR. It writes nothing.
func (s *Store) PlanDone(slug string, opts DoneOptions) (*DonePlan, error)

// Apply writes the ADR and removes the change folder.
func (p *DonePlan) Apply() (*DoneResult, error)

func (s *Store) Done(slug string, opts DoneOptions) (*DoneResult, error) // PlanDone, then Apply
```

The CLI's per-slug checks move into the planning step so a batch runs them all first: the unfinished-run check, the
final gate, and the ADR id clash, passed as `DoneOptions.Checks` because `change` cannot import `orchestrate`. The
decision doc type check stays in the CLI before the first plan: it is one project-level check, and it still runs before
any write. A clash inside the batch counts too. `doneCmd` takes `cobra.MinimumNArgs(1)`. `--force` applies to every
slug.

**Order.** `change.OrderDone(store, slugs)` sorts the batch so a change comes after the changes it depends on, using a
stable topological sort over `depends_on` entries that name another slug in the batch, with ties kept in argument order.
A dependency outside the batch is not required to be closed: `Dependencies.Met` already treats an active change at
`done` as met, and a closed one leaves its ADR. The reason for the order is partial failure. If apply stops after two of
four, the closed ones are a dependency-respecting prefix, never a dependent whose dependency is still open. A cycle or a
duplicate slug is refused in the plan.

**Reporting.** A refused batch prints one block per slug that has a problem, with every reason, in argument order, then
a summary line, `nothing closed: 2 of 4 changes are not ready`. A successful batch prints the existing `wrote`/`removed`
lines per change. A `cleanupRun` failure does not undo a close, so the batch records it, finishes the rest, and exits
non-zero with the list.

### The landing hint

`landSession.printDone` becomes a small function, `closeHint(dir, slug)`, that reads the main tree after landing:

| closeout.md in the main tree | Hint |
|---|---|
| exists, `draft: true` | `next: read changes/<slug>/closeout.md, delete "draft: true", then good-vibes done <slug>` |
| exists, no marker | `next: good-vibes done <slug>` |
| missing | `next: write the close-out with the close skill, then good-vibes done <slug>` |

Every named command or skill exists. `land-batch` reuses the function for its list of slugs. A file the hint cannot read
is treated as missing, because writing the close-out is the safe next step and `done` reports the real error.

### Config

```toml
[implement.closeout]
# Draft closeout.md at the end of an orchestrated run, after the final gate.
draft = true
# Role that drafts it: harness, harness:tier, or harness@model. Empty uses the
# final gate's worker.
worker = ""

[implement.prompts]
# Replacement close-out draft template. Empty uses the embedded prompt.
closeout = ""
```

`config show --origin` covers the keys. A run saves the resolved worker and the prompt override in its record, so a
resume does not depend on later config. Profiles do not carry `closeout`; the plain keys apply to every profile.

### Files

- `internal/orchestrate`: `closeout.go` (the step, guard, repair loop, state transitions), `prompts/closeout.md`, the
  `StepCloseout` kind, the `CloseoutState` field and its resolution at run start, and the rollup and summary reads.
- `internal/runview`: label `StepCloseout` where `StepFinalFix` is labeled, and show the close-out line.
- `internal/change`: `closeout_guide.md`, the draft marker parse, `PlanDone`/`Apply`, `OrderDone`.
- `internal/config`: `implement.closeout.*`, `implement.prompts.closeout`, defaults, and the init template and golden.
- `internal/cli`: batch `doneCmd` and `closeHint`.
- `internal/templates`: the `close` skill and the `AGENTS.md` block, with goldens.

### Rejected

- **A new checkpoint for the draft.** It would give usage a home, but `CommitPlans`, the phase grouping, task counts in
  the views, and landing would all learn a new kind for a file that is not a task. Folding into the last checkpoint is
  how `summary.md` already lands.
- **Draft after the summary.** The turn could read `summary.md`, but its spend would miss the summary's totals, or the
  summary would be written twice.
- **Draft in a separate session after landing.** That is today's cost.
- **The binary builds the close-out from templates.** It would lose the judgment the close-out exists for.
- **Fail the run when the draft fails.** The code is approved; losing a run's `done` status over a prose draft is the
  wrong trade, and a failed draft has a manual fallback.
- **No marker; trust the person to read.** Batch `done` makes it one keystroke to close unread drafts, which the
  proposal forbids. The marker makes the review a recorded edit.
- **Close in dependency order only when `depends_on` is satisfied outside the batch.** `Dependencies.Met` already allows
  an open dependency at `done`, and requiring more would block valid batches.

## Verification

- `go test ./...` and `golangci-lint run ./...` pass.
- **Draft, happy path** with a fake harness: a run ends with `closeout.md` in the change folder with `draft: true` and
  the four sections, `CloseoutState.Status = drafted`, the file present in the last checkpoint's tree, and the file
  present on the branch after landing. `CommitPlans` returns the same plans as a run with `draft = false`.
- **Config:** `draft = false` writes no state and starts no turn; an unset `worker` uses the final gate's worker; a
  named role is saved in the run record; `implement.prompts.closeout` replaces the template.
- **Failure policy:** a turn that errors, a turn that times out, and a file that is missing each end the run `done` with
  `failed` and a reason, and the summary says so. An invalid file gets exactly one repair turn in the same session. A
  hosted turn that blocks stops the run, and the resume finishes the same turn.
- **Resume:** stop after the final gate and resume: the draft runs once. Resume a run with `drafted` or `failed`: no
  second turn. Resume a run saved before the field exists: no draft and no error.
- **Existing file:** a non-draft `closeout.md` is kept and the state becomes `drafted` with no turn; a leftover draft is
  replaced.
- **Guard:** a draft turn that edits another file, ticks a box, or moves the branch has those changes undone, keeps its
  `closeout.md`, and logs a warning.
- **Guide drift:** the `close` skill contains `change.CloseoutGuide` verbatim, and the prompt renders it.
- **Usage:** a run with a draft reports its spend in the run total and per-model rows, and in no phase or task row.
- **Batch `done`:** four ready changes close in one command, in dependency order, with the right ADRs and no folders
  left. One change with an unchecked task, one with no close-out, one with `draft: true`, one with an unfinished run,
  and one whose ADR id clashes each make the whole command write nothing, and the message names every problem by slug. A
  cycle and a repeated slug are refused. `--force` applies to all. A `cleanupRun` error closes the rest and exits
  non-zero.
- **Draft marker in `done`:** a single-slug `done` on a draft is refused; deleting the line passes; a close-out with no
  marker passes as before; the ADR contains no front matter from the draft.
- **Hint:** the three `closeHint` cases print the exact lines; every command and skill they name exists.
- This repo: after the last phase, run a small orchestrated change end to end and check the draft is readable, passes
  `done`'s section check, and that its spend shows in `status`.

## Risks

- **Draft quality and cost.** A weak draft that a tired reviewer skims into an ADR is worse than none. The marker forces
  one real look, the guide is the same text the skill gives, and the draft model is configurable. The turn is one more
  paid call per run, on by default; `draft = false` turns it off.
- **Prompt and skill drift.** Two copies of the rules would diverge. The shared guide and the verbatim-contains test are
  the guard; a test that only checks the skill file exists would not be enough.
- **Resume edge cases.** The step sits where the run is already `done`-adjacent. A stop mid-turn leaves `pending`, and
  the turn reruns from a fresh session, so the first turn's spend is lost to the rollup unless the window is closed on
  the stop path. The resume tests pin this.
- **Folding with no checkpoint.** A run that wrote no checkpoints, such as an all-ticked design, never lands its draft,
  as with `summary.md` today. The draft then exists only in the worktree.
- **The marker becomes a rubber stamp.** People may delete the line without reading. That is a person's choice, but the
  binary cannot tell. It still beats the status quo, where nothing marks a close-out as unread.
- **`--force` is overloaded.** It now also skips the draft check. A person forcing past unfinished tasks to close
  something also skips the draft review; the message says each check it skipped.
- **Partial batch failure.** A write error halfway leaves some changes closed. Dependency order keeps the closed ones a
  consistent prefix, and the error lists what closed and what did not, so the rerun is `done` on the rest.
- **Invariants.** The change adds a binary-owned run field and an agent-written file that a person promotes by deleting
  a line. It does not move ownership: the agent still writes prose and a person still decides. It amends neither
  `ARCHITECTURE.md` nor existing glossary terms; it adds one term.

## TODO

Effort: medium (adds a step to the run loop with saved state, resume, and usage effects, and splits `done` into a plan
and an apply that must stay all-or-nothing)

### Phase 1: Close several changes at once

Effort: easy (splits one function along its existing check-then-write line and follows the dependency resolver's
patterns, with local verification)

- [x] Split `Store.Done` into `PlanDone` and `Apply`, move the CLI's per-slug checks into the plan, add `OrderDone`, and
      make `good-vibes done` take several slugs: refuse the whole batch up front with every problem named by slug, close
      in dependency order, and report `cleanupRun` errors without undoing a close; update `docs/reference/commands.md`
      and `docs/concepts/change-lifecycle.md`

### Phase 2: Draft the close-out in the run

- [x] Add the draft turn: `implement.closeout.*` and `implement.prompts.closeout` config with defaults and the init
      template and golden, `CloseoutState` saved at run start, `prompts/closeout.md` with `change.CloseoutGuide`, the
      step in `complete` before the summary with the tree guard, the `draft: true` marker, folding into the last
      checkpoint, and the `StepCloseout` label in `runview`; add the **Close-out draft** term to `GLOSSARY.md`
- [x] Make the step safe to leave and resume: soft failure with a saved reason, one repair turn, skip an existing
      non-draft close-out, resume without a second turn, usage in `CloseoutState` read by the usage rollup and the
      summary, and a `close-out` line in the summary and `status`
- [x] Make `done` refuse a close-out that still carries `draft: true`, naming the line to delete, with `--force`
      skipping the check and the message listing the checks it skipped; update `docs/reference/commands.md`
- [x] Docs: describe the draft turn and its keys in `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md`

### Phase 3: Point people at the right next step

Effort: easy (edits skill and template text, replaces one print with a three-case function, and refreshes goldens)

- [x] Replace `landSession.printDone` with `closeHint`, so the landing hint names a command or skill that exists for
      each close-out state
- [x] Update the `close` skill to hold `change.CloseoutGuide` verbatim and to say what to do with a drafted close-out:
      review it, fix it, delete `draft: true` once a person agrees. Update the `AGENTS.md` block's close step in
      `internal/templates/files/agents.md`, refresh the goldens, and run `good-vibes docs lint`

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
