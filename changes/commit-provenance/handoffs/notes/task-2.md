# Task 2 notes

## Done

- `orchestrate` builds one `provenance.Task` per task checkpoint from `Checkpoint.Task` and `Checkpoint.Message`.
- Task commits write one `Task` trailer, phase commits one per constituent task, and squash commits every task.
- Task text drops backticks, keeps the first sentence, and caps at 60 runes on a word boundary with `...`.
- Final and close commits, and checkpoints with no task number, write no `Task` trailer.
- Documented the line in the commit section of `docs/concepts/orchestrated-runs.md` and added the **Provenance
  trailers** term to `GLOSSARY.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `provenance.Parse(message).Tasks` already returns the new lines, deduped by task number, from task, phase, and squash
  messages. The lines sit between `Phase` and `Ticket`.
- A squash commit GitHub creates outside `good-vibes` has no `Task` lines yet; the publish trailer block is a later task.
- The concept doc is at its line budget. The trailer paragraph now occupies three lines, so later edits to that section
  must trim as much as they add.

## Commit

Write task provenance trailers on run commits

A commit body now names the task that produced it, so history still explains itself after the design is deleted. Phase and
squash commits list every task they fold in, while final and close commits stay change-level.
