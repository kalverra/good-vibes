# Phase 1: Workers write task notes

## Done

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

## Deviations

- The reuse test from the earlier check-reuse change had to change. A task's note is a new untracked file, and a check
  with no `paths` keys on the whole worktree, so its input digest no longer holds from one task to the next.
  `TestRunRecordsReusedTaskChecks` became `TestRunReusesTaskChecksOnFixRound`: one task, and its fix round reuses the
  first gate's pass because the note has stopped changing.
- The design's risk said `docs lint` checks notes because they are Markdown under `changes/`. `good-vibes docs lint`
  walks only the configured docs root, so notes are not linted. The design's Risks section is corrected.

## Open issues

- The worker rules still contain "Do not reword a task. If the design is wrong, stop and say so." beside the new
  correction rule. The two are compatible if the old line means a wrong task text, but a worker can read them as
  contradictory. A later prompt cleanup should separate the two cases.
- The note-fix transcript is `worker-note-p<n>-t<n>.log`. The transcript list in `docs/concepts/orchestrated-runs.md`
  does not name it; phase 2 already owns rewriting that list.
- `NoteAsked` is saved before the note-fix turn. A crash during that turn resumes to the placeholder path instead of
  asking again. That favors never looping on a note, but it means one crash costs the note.
- A placeholder body is `The worker wrote no notes.` with `None.` forward sections. Phase 2 must keep placeholders out of
  the fresh-worker brief as the design says, and decide whether the assembled handoff marks them.

## Next-phase notes

- Notes are `handoffs/notes/task-<global>.md` and `handoffs/notes/phase-<n>-fix.md`; `Docs: none` tasks and tasks that
  predate this change have no note file. `change.CheckTaskNote` is the single definition of a usable note.
- `renderHandoff` still runs and still writes `phase-<n>.md`, but it no longer carries the design-correction rule.
  `prompt_checks_test.go` asserts that absence, so removing the handoff turn means deleting or rewriting that
  assertion along with the prompt and its transcript test.
- The test fake harness now writes notes for every `StepTask` and `StepPhaseFix` by default. `skipNoteWrite` and
  `skipFirstNote` drive the placeholder and one-ask paths; reuse them rather than adding a second fake.
- Keep notes under `HandoffsDir/NotesDir`. `LatestHandoff` and `ForwardHandoff` match only `phase-<n>.md` at the top of
  `handoffs/`, so moving notes up would break the readers listed in the design.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/change/change.go`
- `internal/change/handoff.go`
- `internal/change/handoff_test.go`
- `internal/orchestrate/checks_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 4.4s, test 39.9s, docs 900ms; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
