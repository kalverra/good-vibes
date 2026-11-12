# Phase 2: The binary writes the phase handoff

## Done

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

## Deviations

None.

## Open issues

- Placeholder notes (`The worker wrote no notes.` with `None.` forward sections) are assembled verbatim under `Done`, so
  nothing in the handoff marks them as a binary placeholder. Phase 3 must keep them out of the fresh-worker brief;
  `CheckTaskNote` accepts them, so the brief needs an explicit placeholder check.
- The handoff step no longer has a harness turn. The step kind and events stayed, but no real run in this phase exercised
  the panel or dashboard through a handoff, and `herdr-app check` was not run here.
- `phaseNotes` takes a task's text from its checkpoint message and adds the phase fix note once. A phase that stopped
  before any approval never reaches assembly, so this is safe today, but a future phase-level note needs its own
  checkpoint marker.
- Clearing a stale `Pending = "worker"` on resume does not settle the old live agent. That matches the design's "not
  settled", but the old turn's usage is lost.

## Next-phase notes

- Phase 3 adds `## Earlier tasks in this phase` to a fresh task session's first prompt. Read notes with
  `change.TaskNoteName(global)` from `HandoffsDir/NotesDir`, skip `Docs: none` tasks and placeholders, and cap the brief
  at 6 KB. Fix rounds carry nothing because the live session already has it.
- Placeholders are distinguishable only by their body. Put that check beside `CheckTaskNote` or `AssembleHandoff` so the
  brief and the handoff agree on what counts as a real note.
- Keep notes under the notes folder. `LatestHandoff` and `ForwardHandoff` match only `phase-<n>.md` at the top of
  `handoffs/`, so moving notes up would break the next-phase prompt, `groupHandoffs`, `allHandoffs`, and the summary.
- Anything that maps a step to a worker session must not assume `StepHandoff` has one. The step stays for views, but the
  binary owns it.
- `change.AssembleHandoff` is pure. Reuse it from tests or views that need the handoff without starting a run.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/change/handoff.go`
- `internal/change/handoff_test.go`
- `internal/orchestrate/checks_test.go`
- `internal/orchestrate/export_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/step.go`
- `internal/orchestrate/summary_test.go`
- `internal/orchestrate/usage_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: lint 3.1s, test 33.4s, docs 0s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
