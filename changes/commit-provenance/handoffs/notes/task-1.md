# Task 1: Add `internal/provenance`

## Done

- Added `internal/provenance` with the `Change`, `ADR`, `Phase`, `Task`, and `Ticket` keys, `Trailers` and `Task` types,
  `Format`, `Parse`, and `PRNumber`.
- `Format` emits the trailer block in key order, skips empty values, and dedupes values and task numbers.
- `Parse` scans every line for a trailer, allows leading list markers and indentation, and dedupes values in order.
- `PRNumber` reads the last trailing `(#123)` on a subject.
- Reworked `orchestrate`'s commit formatter to build `provenance.Trailers` and call `provenance.Format`; existing commit
  messages are byte-identical.

## Deviations

None.

## Open issues

- `orchestrate` still writes no `Task` trailer. Task 2 adds it from `Checkpoint.Task` and `Checkpoint.Message` so this
  task can keep existing goldens unchanged.
- A `Task` line needs a leading number. `Parse` ignores a `Task:` line whose value is not `N` or `N (text)`.

## Next-phase notes

- Phase 2 can read commit bodies with `provenance.Parse`; `Trailers.Changes` and `Trailers.ADRs` are already deduped.
- Task 2 should add `Task` entries only when `Checkpoint.Task > 0`, one per task for phase and squash commits, and none
  for final or close commits. It also owns the `docs/concepts/orchestrated-runs.md` and `GLOSSARY.md` updates.

## Commit

Add the provenance trailer package

One trailer vocabulary keeps the commit writer and the history readers
that come next from drifting apart. The orchestrate formatter now formats
through it, and the messages existing runs write stay byte-identical.
