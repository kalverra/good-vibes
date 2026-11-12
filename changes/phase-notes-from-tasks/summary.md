---
slug: phase-notes-from-tasks
run: 20261112-001954-phase-notes-from-tasks
outcome: done
generated: 2026-11-12T01:04:50Z
---

# Run summary: phase-notes-from-tasks

## Outcome

- Status: done
- Branch: phase-notes-from-tasks
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 39m58s
- Cost: $0.84
- Fresh input tokens: 1001302
- Cache read tokens: 45868326
- Cache write tokens: 0
- Output tokens: 216740

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 47086368 | $0.84 |

## Phases

### Phase 1: Workers write task notes

Tasks:

- [x] Ask every task worker for `handoffs/notes/task-<global>.md` with Done, Deviations, Open issues, and Next-phase notes, and move the design-correction rule from the handoff prompt into the task prompt. Add `change.CheckTaskNote`, check the note after each worker turn with one short note-fix turn per task (`NoteAsked` on the cursor, outside the gate and round budgets), then a placeholder and a warning. Have phase fix turns write `phase-<n>-fix.md`. Test the note-fix turn, the placeholder path, budgets left untouched, and `Docs: none` tasks. Docs: the task notes and the check in the loop section of `docs/concepts/orchestrated-runs.md`.

Phase totals: 1 checkpoints, 10m41s, $0.20, 10594553 input / 60562 output / 10375680 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

- Every task worker is asked for `changes/<slug>/handoffs/notes/task-<global>.md` from a new `## Task notes` prompt
  section. It names Done, Deviations, Open issues, and Next-phase notes, asks for the note last, and asks for a rewrite
  on a fix round. The design-correction rule moved from the handoff prompt into this section; the handoff prompt no
  longer asks the worker to edit the design.
- The gate-fix prompt adds the note line, and a phase review fix turn writes `handoffs/notes/phase-<n>-fix.md` through
  `writePhaseFixNote`.
- The change package gained `NotesDir`, `TaskNoteName`, `PhaseFixNoteName`, and `CheckTaskNote`. The check reports a
  missing body, a missing `Done`, or an empty `Done`; `LatestHandoff` ignores the `notes/` folder.
- `lane.ensureTaskNote` checks the note after every worker turn. A missing note gets one short note-fix turn in the live
  session, recorded as `NoteAsked` on the cursor and cleared on approval and at the start of a task. That turn spends no
  round, attempt, verify failure, or repeat count. A note still missing after the ask gets a placeholder with the task
  text and a warning. The note turn re-runs `checkTaskText`, so a reworded task still stops the run.
- Tests cover the note-fix turn and its untouched budgets, the placeholder path, `Docs: none` tasks with no note, the
  phase fix note, `CheckTaskNote`, the note names, and `LatestHandoff` skipping the folder. The loop section and the
  handoff paragraph in `docs/concepts/orchestrated-runs.md` describe the notes and the check.

### Phase 2: The binary writes the phase handoff

Tasks:

- [x] Add `change.AssembleHandoff` and have `endPhase` build `phase-<n>.md` from the phase's approved tasks, their notes, the phase fix note, `phaseFiles`, and the run log, then run the existing handoff review and checkpoint. Remove `renderHandoff`, the handoff usage window, and the handoff worker turn. On resume, clear a stale pending handoff turn and keep an existing worker-written handoff when the phase has no notes. Test assembly, a lane group, the summary's Done copy, and both resume cases. Docs: rewrite "Handoffs and commits", the worker sessions paragraph, the usage lines about the handoff turn, and the transcript list in `docs/concepts/orchestrated-runs.md`.

Phase totals: 1 checkpoints, 12m8s, $0.26, 17385172 input / 61962 output / 17091664 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

- `change.AssembleHandoff` builds `phase-<n>.md` from the phase's approved tasks in checkpoint order, each task's note
  under `handoffs/notes/`, the phase review fix note, the phase's changed files, and the run log. `TaskNote`,
  `HandoffFilesSection`, and the section helpers live beside it. Assembly is deterministic, so a resume that stopped
  anywhere in the phase end rebuilds the same file. Only a note's `Done` is required; a forward section lists only notes
  whose section has content other than "None.", and a section with no entries reads "None.". A `Docs: none` task keeps
  its task line and reads "No worker turn.".
- `lane.endPhase` runs no worker turn. It clears a stale `Pending = "worker"` marker and its in-flight window, marks the
  `handoff` step, assembles the file, runs the existing handoff review when `shouldReviewHandoff` says so, appends
  `## Reviewer check`, and re-snapshots the phase's last checkpoint. `checkpointHandoff` no longer takes handoff usage.
- Removed `renderHandoff`, `handoffPrompt`, `writeThisPhase`, `writeList`, `renderFilesTouched`, `beginHandoff`, the
  `BeginHandoff` test helper, and the handoff usage window. `StepHandoff` and `EventHandoffStart`/`EventHandoffDone`
  stay, so views still show a handoff step with no agent behind it.
- Resume keeps an old worker-written `phase-<n>.md` when the phase has no notes, adding only the missing `Files touched`
  and `Run log` sections. A phase with notes assembles over the old file.
- Tests cover assembly with empty sections, "None.", missing sections, and a missing note; a run with two real tasks
  and a `Docs: none` task; the parallel-group lane test where each lane's handoff comes from its own note and files;
  the summary's copied `Done`; and both resume cases. Tests that waited on a handoff worker or a
  `worker-handoff-p<n>.log` were removed or rewritten.
- Docs: `docs/concepts/orchestrated-runs.md` rewrites "Handoffs and commits", the worker sessions and resume
  paragraphs, the in-flight usage lines, and the transcript list. `GLOSSARY.md` drops the handoff transcript entry.

### Phase 3: Brief fresh workers with earlier notes

Tasks:

- [x] Add `## Earlier tasks in this phase` to a fresh task session's first prompt from earlier approved tasks' notes in the same phase, skipping placeholders and `Docs: none` tasks and capping at 6 KB. Test a fresh second task, a fix round without the brief, and the cap. Docs: the first-turn document list in `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 17m10s, $0.37, 18889903 input / 94216 output / 18400982 cache read / 0 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

- `change.EarlierTasksBrief` renders `## Earlier tasks in this phase` from earlier approved tasks' notes in the same
  phase: each `### Task <n>: <text>` line, its `Done`, and its forward sections as `####` headings. It skips `Docs:
  none` tasks, placeholder notes, and notes without a usable `Done`.
- `EarlierTasksBriefLimit` caps the section at 6 KB. Over the cap it drops the oldest tasks' `Done` bodies first, then
  drops the oldest tasks whole, so the newest decisions survive longest.
- `change.IsPlaceholderNote` and `change.PlaceholderNoteDone` give the brief and the binary's placeholder one shared
  definition, and `renderPlaceholderNote` writes the constant instead of a second copy of the text.
- `lane.earlierTaskNotes` collects the phase's earlier checkpoints in order and reads each note from
  `HandoffsDir/NotesDir`. `lane.workerTurn` appends the brief only when `promptDocs` reports a fresh session, so gate and
  review fix rounds in the live conversation carry nothing.
- `workerPrompt.Earlier` plus `writeEarlierTasks` place the brief after the checks section, and the prompt keeps the
  previous phase's handoff through the existing `latestHandoff`.
- Tests cover a fresh second task that receives the first task's `Done` and forward notes, a first task with no brief, a
  review fix round that leaves it out, skipped `Docs: none` and placeholder tasks, and both stages of the 6 KB cap.
  Docs: the first-turn document list in `docs/concepts/orchestrated-runs.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none
