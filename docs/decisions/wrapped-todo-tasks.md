---
id: adr-wrapped-todo-tasks
title: Read wrapped TODO tasks
type: decision
summary: Read the whole task, including its continuation lines, so a reflowed task means the same thing as an unwrapped one.
area: changes
closed: "2026-11-01"
---

# Read wrapped TODO tasks

## Context

Markdown is formatted by `rumdl` with `reflow = true`, so any task longer than 120 columns is split into a checkbox line
and one or more indented continuation lines. The TODO parser reads only the checkbox line. The rest of the task is
silently dropped from the prompt, from `good-vibes status`, and from run state.

Today the design skill works around this by telling authors to keep every task on one line under 120 columns. That is a
rule people must remember, and a task that goes over the limit fails quietly rather than loudly. The markdown-lint
close-out already listed this as a follow-up.

A wrapped task is parsed as a shorter task than the one the author wrote. The implementer sees a truncated instruction,
and the binary matches, ticks, and reports a task using text that no longer matches the design file. Nothing reports the
loss, so the work can drift from the design without anyone noticing.

## Goals and non-goals

Parse multi-line indented tasks in design TODO sections without truncation. Non-goals: supporting arbitrary nested
checkbox hierarchies.

## Decision

Read the whole task, including its continuation lines, so a reflowed task means the same thing as an unwrapped one. Keep
the checkbox line as the anchor for ticking, and treat the wrapped text the same way the author wrote it. Then remove
the one-line rule from the design skill and docs, because the parser no longer depends on it.

## Consequences

A design task can be any length. `rumdl` may split it across lines, and the parser still reads the whole instruction, so
the prompt, status, and run state agree with the design file. The design skill no longer carries a rule that people had
to remember and that failed silently when forgotten.

Harder: a plain indented bullet under a task now joins that task's text, and a blank line ends it. A task that needs
multiple paragraphs still cannot be expressed. Joined text loses intentional hard line breaks, which is acceptable
because the formatter already treats list items as reflowable prose.

Revisit the boundary rules if anybody needs multi-paragraph tasks. At that point a task needs an explicit end marker,
not a blank line.

## Alternatives considered

- **Warn when a task has a continuation line.** This was the follow-up in the markdown-lint close-out. Rejected: it
  keeps the author burden and leaves the parser truncating. Reading the text fixes the cause.
- **Require indentation that matches the checkbox marker.** Rejected: `rumdl` aligns continuation lines to the text
  column, hand-wrapped lines vary, and any leading whitespace is the stable signal.
- **Keep every task on one line.** Rejected: it is easy to forget, and going over 120 columns silently shortens the
  task.

## Implementation notes

- A task continues through indented, non-blank lines until a blank line, heading, checkbox, fence, or dedented line.
  Fences are still skipped and end the current task.
- An indented checkbox stays a separate task, matching the old behavior. An indented plain bullet joins the task.
- `Task.Line` still points at the checkbox line, so `SetTaskDone` and `RevertTicks` only rewrite the box. Existing
  whitespace normalization made the longer text match without changes.
- The installed `good-vibes` binary must be rebuilt before the checkout's own wrapped tasks read correctly.

## Follow-ups

- Support multi-paragraph tasks with an explicit end marker, if a design ever needs one.
- Make `good-vibes check` report an indented non-checkbox line that has no task above it, so stray prose in a TODO is
  not silently ignored.
