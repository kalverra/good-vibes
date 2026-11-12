# Phase 3: Brief fresh workers with earlier notes

## Done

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

## Deviations

None.

## Open issues

- The brief keeps a forward section whose body is `None.`, so a quiet earlier task still adds a few lines. The cap
  bounds the size, but omitting those sections would trim the noise.
- The cap can drop the section entirely. If one note's forward sections alone exceed 6 KB, every entry is removed and
  the prompt simply has no `## Earlier tasks in this phase`. That is the design's drop order, but a run with one huge
  note briefs nothing rather than truncating that note.

## Next-phase notes

- The brief reads notes through `change.TaskNoteName(global)` from `HandoffsDir/NotesDir`; `EarlierTasksBrief` is pure
  and takes `[]change.TaskNote`, so tests and views can reuse it without a run.
- Only fresh task sessions get the brief. A new prompt path that starts a conversation will not carry earlier notes
  unless it wires `EarlierTasksBrief` the way `lane.workerTurn` does.
- `change.CheckTaskNote` still accepts a placeholder; `change.IsPlaceholderNote` is the separate check that keeps
  placeholders out of prompts. Keep the two beside each other so the handoff and the brief agree on what is real.
- The 6 KB cap counts the rendered section including its heading, so any future header changes move the effective
  payload size.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/change/handoff.go`
- `internal/change/handoff_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/run_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: lint 5.9s, test 39.5s, docs 700ms; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
