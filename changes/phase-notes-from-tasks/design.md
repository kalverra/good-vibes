# Design: Write handoff notes while the task's context is live

## Context

The phase handoff lives in the orchestrate package. `lane.endPhase` runs after the phase's last task (sequential runs
from `run.go`, lanes from `group.go`). It runs the phase review when cadence is `phase`, then starts a fresh worker
session (`delete(Sessions, "worker")`) and sends `renderHandoff`. That prompt carries the design, the latest handoff,
the phase's approved task texts (`phaseTasks`, from checkpoints), and the files changed since the phase base
(`phaseFiles`). The worker writes `handoffs/phase-<n>.md` with `Done`, `Deviations`, `Open issues`, and
`Next-phase notes`, and may edit the design's approach and risks. The binary then appends `## Files touched` (unless
the worker wrote it) and `## Run log`, runs `reviewHandoff` when `shouldReviewHandoff` says so, appends
`## Reviewer check`, and `checkpointHandoff` re-snapshots the phase's last checkpoint with the handoff turn's usage.

```mermaid
flowchart LR
  T[last task approved] --> PR[reviewPhase, phase cadence only]
  PR --> HW[fresh worker: renderHandoff turn]
  HW --> F[append Files touched + Run log]
  F --> HR{shouldReviewHandoff}
  HR -- yes --> RV[reviewHandoff, append Reviewer check]
  HR -- no --> CP
  RV --> CP[checkpointHandoff re-snapshot]
```

Readers of the handoff file:

- `change.LatestHandoff` and `change.ForwardHandoff` feed the next phase's first worker turn (`promptDocs`). They match
  only `phase-<n>.md` at the top of `handoffs/` and skip directories.
- `integrate.go` (`groupHandoffs`, `phaseHandoff`) and `final.go` (`allHandoffs`) read the forward sections.
- `summary.go` copies each handoff's `Done` section into the run summary.
- The feed exposes the latest handoff path, and the panel shows a Handoff button.

Invariants that stay: only the binary ticks boxes and commits; the worker may not reword a task (`checkTaskText` stops
the run); the design's approach and risks may be corrected; a lane works in its own worktree, and its change folder
reaches the run worktree when it lands; the handoff reaches the branch through `checkpointHandoff`.

The worker prompt (`renderWorker`) today says "Do not write the phase handoff; the phase end asks for it." Task worker
sessions are task-scoped: fix rounds continue the session, approval ends it.

## Approach

### Task notes

Each task's worker writes one note file in the same turn as the code:
`changes/<slug>/handoffs/notes/task-<global>.md`, where `<global>` is the run-wide task number the prompt already shows.
A phase fix turn (phase cadence) writes `handoffs/notes/phase-<n>-fix.md`. The `notes/` subfolder keeps these out of
`LatestHandoff`, which ignores directories. Lanes write into their own worktree, so global numbers never collide and
notes land with the lane like the rest of the change folder.

```markdown
# Task 4: <task text>

## Done

- What landed, in one to five bullets.

## Deviations

- Where the design was wrong and what this task did instead. "None." when nothing.

## Open issues

## Next-phase notes
```

The section names match `change.ForwardHandoff`, so the same helper cuts a note to its forward sections. Only `## Done`
is required and must be non-empty. A missing forward section means none.

The worker prompt replaces "Do not write the phase handoff" with a `## Task notes` step: the path, the four sections,
"write it last, after the code", "rewrite it on a fix round so it describes the final state", and "correct the
design's approach or risks in place when they are wrong; never reword a task". The design edit rule moves from the
handoff prompt to the task prompt. The gate-fix prompt adds one line: update the note if the fix changed what landed.

### The notes check

After each worker turn, before verify, the binary reads the note. A pure function in the change package,
`change.CheckTaskNote(body) error`, reports a missing file or an empty `Done`.

```mermaid
stateDiagram-v2
  [*] --> WorkerTurn
  WorkerTurn --> CheckNote
  CheckNote --> Verify: note ok
  CheckNote --> NoteFix: missing, not asked yet
  NoteFix --> CheckNote: short note-fix turn in the live session
  CheckNote --> Placeholder: missing after one ask
  Placeholder --> Verify: binary writes "The worker wrote no notes." and warns
  Verify --> [*]
```

The send-back is its own budget of one per task, saved on the cursor as `NoteAsked` and cleared on approval. It does
not count against `verify.max_fails` or `max_rounds`: a forgotten note is not a broken tree, and spending a gate
failure on it would make the stop rules lie. The note-fix turn uses a short prompt (task line, note path, sections) in
the live session, like the gate-fix prompt, so the worker writes from what it already knows. If the note is still
missing, the binary writes a placeholder note with the task text and reports a warning; the run never stops for a note.
`Docs: none` tasks get no worker turn and no note.

### Assembling the phase handoff

`endPhase` no longer runs a worker turn. After `reviewPhase`, the binary builds `phase-<n>.md` from the phase's
approved tasks, their notes, the files, and the run log. `renderHandoff`, `handoffPrompt`, the handoff usage window
(`beginHandoff`), and the `worker-handoff-p<n>.log` transcript go away. `EventHandoffStart` and `EventHandoffDone`
stay, so views keep their "writing the phase handoff" lines. The `handoff` step kind is set during assembly, and the
`handoff-review` step during the optional review, so each still shows a step with no agent behind it.

```mermaid
flowchart LR
  CK[phase checkpoints] --> TL[approved tasks in order]
  TL --> AS[assembleHandoff]
  NT[(handoffs/notes/task-N.md)] --> AS
  FX[(handoffs/notes/phase-n-fix.md)] --> AS
  PF[phaseFiles] --> AS
  RL[runLog] --> AS
  AS --> HF[(handoffs/phase-n.md)]
  HF --> HR{shouldReviewHandoff}
  HR -- yes --> RV[reviewHandoff on assembled note]
  RV --> HF
  HF --> CP[checkpointHandoff]
```

Assembly is a pure function in the change package, `change.AssembleHandoff(phase, []TaskNote, files, runLog) string`,
where a `TaskNote` holds the global number, task text, and note body ("" for `Docs: none` or a missing note). The output
keeps today's headings, so every reader works unchanged:

```markdown
# Phase 2: <name>

## Done

### Task 3: <task text>

<note Done>

### Task 4: Docs: none (reason)

No worker turn.

## Deviations

### Task 3

<note Deviations>

## Open issues

None.

## Next-phase notes

### Task 4

...

## Files touched

## Run log
```

A forward section lists only tasks whose note has that section with content other than "None."; a section with no
entries reads "None.". The phase fix note joins as `### Phase review fix`. Files touched always comes from
`phaseFiles`; nothing has to be preserved from a worker anymore. Assembly is deterministic, so a resume that stopped
anywhere in `endPhase` just builds the file again.

The handoff review is unchanged: `shouldReviewHandoff` decides, `reviewHandoff` reads the assembled file, and
`## Reviewer check` is appended. `checkpointHandoff` still re-snapshots the last checkpoint so the notes folder, the
handoff, and any design corrections reach the branch; it adds no handoff usage because there is no handoff turn.

### Resume

A run saved by the old binary may stop with `Pending = "worker"` during a handoff turn. `endPhase` clears that marker
and assembles; the old turn's live agent is not settled. A phase whose tasks predate notes assembles with their task
text and an empty note, so `Done` lists the tasks and forward sections say "None.". If an old worker already wrote
`phase-<n>.md` and no task in the phase has a note, `endPhase` keeps that file and only adds the missing sections, so a
resumed old run does not lose a handoff it already paid for.

### Brief for fresh task workers

When a task turn starts a fresh session, the prompt adds `## Earlier tasks in this phase` after the checks: for each
earlier approved task in the same phase, the task line, its `Done`, and its forward sections. It skips `Docs: none`
tasks and placeholders, and caps at 6 KB, dropping the oldest tasks' `Done` first and then the oldest tasks. Fix-round
turns carry nothing, because the session already has it. The previous phase's handoff still arrives through
`latestHandoff` as today.

```mermaid
sequenceDiagram
  participant L as lane.workerTurn
  participant N as notes folder
  participant P as renderWorker
  L->>N: read notes for earlier tasks in this phase
  N-->>L: Done + forward sections
  L->>P: Brief (capped), only when the session is fresh
  P-->>L: prompt with "Earlier tasks in this phase"
```

### Rejected options

- **Handoff from the last worker's live session.** Still one more turn, inherited context costs 2x to 7x a cold start
  in the sampled run, and it covers only the last task's decisions.
- **Notes inside the checkpoint message or run state.** The handoff folder is already the place readers, the branch,
  and `done` look; state is the binary's bookkeeping, not prose for people.
- **Counting a missing note as a gate failure.** It would feed the repeat-failure stop and the verify chip for
  something that is not a broken tree.
- **Making the worker append to one shared phase note.** Fix rounds rewrite their own task's note cleanly; a shared
  file invites one task editing another's notes.

## Verification

- A three-task phase with a `Docs: none` task: each worker turn writes its note; the assembled `phase-<n>.md` lists all
  three tasks under `Done` in order, the `Docs: none` task as "No worker turn.", forward sections per task, Files
  touched, and the run log. No `worker-handoff-p<n>.log` exists and no worker turn ran after the last approval.
- A worker that skips the note gets one note-fix turn in the same session, then verify runs. A worker that skips it
  twice gets a placeholder note and a warning; the task is approved; `VerifyFails`, `Repeats`, and the round are
  unchanged.
- A verify failure followed by a fix: the note's final content is what the handoff shows.
- Phase cadence with a review fix round: the fix turn writes `phase-<n>-fix.md`, and the handoff shows it.
- `reviewer_session = "phase"` with task cadence: the handoff review runs on the assembled note and appends
  `## Reviewer check`.
- A parallel group with two lanes: each lane's notes and handoff land in the run worktree, `groupHandoffs` and the
  final gate read both, and global numbers do not collide.
- The second task of a phase in a fresh session gets `## Earlier tasks in this phase` with the first task's note; a fix
  round does not repeat it; an oversized brief is capped at 6 KB.
- Resume: a saved run with `Pending = "worker"` at the handoff step assembles without a worker turn; a run whose
  phase already has an old worker-written `phase-<n>.md` and no notes keeps it.
- `changes/<slug>/summary.md` copies the assembled `Done`; `LatestHandoff` ignores the `notes/` folder.
- Unit tests for `CheckTaskNote` and `AssembleHandoff` cover empty, "None.", missing sections, and a missing note;
  `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

## Risks

- **Thin notes.** Workers may write one-line notes, and no agent writes a phase-level synthesis. We notice in the
  handoffs and in final review findings that cross tasks. The final reviewer and the next phase read every note, and
  the prompt asks for decisions, not a diary.
- **Notes drift from code on fix rounds.** A worker may fix code and forget the note. The gate-fix prompt asks to
  update it, and the reviewer of a task cadence sees the note in the diff.
- **Task notes stay out of check inputs.** A note is a new untracked file in `changes/`, but the binary owns it and no
  check reads it. The gate leaves `handoffs/notes/` out of both the input digest and the changed-file filter, so a
  note-only change neither moves a check's key nor makes a narrow check apply. A check whose `paths` ignore the change
  folder keeps its pass across tasks; a check whose own command reads the notes folder can still see them.
- **Notes are not docs.** `good-vibes docs lint` walks only the configured docs root, so a badly formatted note does not
  fail that check. A project check whose command scans `**/*.md` can still read a note when it runs for another reason.
- **Old runs.** A resumed run from before this change gets a thinner handoff for that phase. The keep-existing rule
  covers the case where the old worker already wrote it.
- **Views that expect a handoff agent.** The panel and dashboard no longer see a worker during the handoff. The step
  kind and events stay, so they show a short handoff step instead of an agent.

## TODO

Effort: medium (crosses the worker prompt, the approval loop, handoff assembly, resume, and lanes, but each piece
follows an existing pattern and the new logic is two pure functions)

### Phase 1: Workers write task notes

- [x] Ask every task worker for `handoffs/notes/task-<global>.md` with Done, Deviations, Open issues, and Next-phase
      notes, and move the design-correction rule from the handoff prompt into the task prompt. Add
      `change.CheckTaskNote`, check the note after each worker turn with one short note-fix turn per task (`NoteAsked`
      on the cursor, outside the gate and round budgets), then a placeholder and a warning. Have phase fix turns write
      `phase-<n>-fix.md`. Test the note-fix turn, the placeholder path, budgets left untouched, and `Docs: none` tasks.
      Docs: the task notes and the check in the loop section of `docs/concepts/orchestrated-runs.md`.

### Phase 2: The binary writes the phase handoff

- [x] Add `change.AssembleHandoff` and have `endPhase` build `phase-<n>.md` from the phase's approved tasks, their
      notes, the phase fix note, `phaseFiles`, and the run log, then run the existing handoff review and checkpoint.
      Remove `renderHandoff`, the handoff usage window, and the handoff worker turn. On resume, clear a stale pending
      handoff turn and keep an existing worker-written handoff when the phase has no notes. Test assembly, a lane
      group, the summary's Done copy, and both resume cases. Docs: rewrite "Handoffs and commits", the worker
      sessions paragraph, the usage lines about the handoff turn, and the transcript list in
      `docs/concepts/orchestrated-runs.md`.

### Phase 3: Brief fresh workers with earlier notes

Effort: easy (one prompt section built from files the binary already reads, following the existing handoff inlining)

- [x] Add `## Earlier tasks in this phase` to a fresh task session's first prompt from earlier approved tasks' notes in
      the same phase, skipping placeholders and `Docs: none` tasks and capping at 6 KB. Test a fresh second task, a
      fix round without the brief, and the cap. Docs: the first-turn document list in
      `docs/concepts/orchestrated-runs.md`.
