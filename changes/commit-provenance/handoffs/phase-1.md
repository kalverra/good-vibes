# Phase 1: Phase 1: Write provenance trailers from one place

## Done

### Task 1: Add `internal/provenance` with the trailer keys, `Format`, `Parse` (every line, list markers allowed, deduped), and `PRNumber`, and switch the orchestrate commit formatter to build `provenance.Trailers` and call `Format`, with byte-identical output for existing goldens.

- Added `internal/provenance` with the `Change`, `ADR`, `Phase`, `Task`, and `Ticket` keys, `Trailers` and `Task` types,
  `Format`, `Parse`, and `PRNumber`.
- `Format` emits the trailer block in key order, skips empty values, and dedupes values and task numbers.
- `Parse` scans every line for a trailer, allows leading list markers and indentation, and dedupes values in order.
- `PRNumber` reads the last trailing `(#123)` on a subject.
- Reworked `orchestrate`'s commit formatter to build `provenance.Trailers` and call `provenance.Format`; existing commit
  messages are byte-identical.

### Task 2: Write a `Task: <n> (<first sentence>)` trailer on task commits, one per task on phase and squash commits, none on final and close commits or when `Checkpoint.Task` is 0. Update the commit section of `docs/concepts/orchestrated-runs.md` and add a **Provenance trailers** term to `GLOSSARY.md`.

- `orchestrate` builds one `provenance.Task` per task checkpoint from `Checkpoint.Task` and `Checkpoint.Message`.
- Task commits write one `Task` trailer, phase commits one per constituent task, and squash commits every task.
- Task text drops backticks, keeps the first sentence, and caps at 60 runes on a word boundary with `...`.
- Final and close commits, and checkpoints with no task number, write no `Task` trailer.
- Documented the line in the commit section of `docs/concepts/orchestrated-runs.md` and added the **Provenance
  trailers** term to `GLOSSARY.md`.

## Deviations

None.

## Open issues

### Task 1

- `orchestrate` still writes no `Task` trailer. Task 2 adds it from `Checkpoint.Task` and `Checkpoint.Message` so this
  task can keep existing goldens unchanged.
- A `Task` line needs a leading number. `Parse` ignores a `Task:` line whose value is not `N` or `N (text)`.

## Next-phase notes

### Task 1

- Phase 2 can read commit bodies with `provenance.Parse`; `Trailers.Changes` and `Trailers.ADRs` are already deduped.
- Task 2 should add `Task` entries only when `Checkpoint.Task > 0`, one per task for phase and squash commits, and none
  for final or close commits. It also owns the `docs/concepts/orchestrated-runs.md` and `GLOSSARY.md` updates.

### Task 2

- `provenance.Parse(message).Tasks` already returns the new lines, deduped by task number, from task, phase, and squash
  messages. The lines sit between `Phase` and `Ticket`.
- A squash commit GitHub creates outside `good-vibes` has no `Task` lines yet; the publish trailer block is a later task.
- The concept doc is at its line budget. The trailer paragraph now occupies three lines, so later edits to that section
  must trim as much as they add.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/harness-folder-access.md`
- `internal/cli/commit_test.go`
- `internal/orchestrate/commit.go`
- `internal/orchestrate/commit_test.go`
- `internal/provenance/provenance.go`
- `internal/provenance/provenance_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 2.7s, markdown 100ms, test 1m50.4s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
