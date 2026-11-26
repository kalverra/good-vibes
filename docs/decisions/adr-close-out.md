---
id: adr-adr-close-out
title: Close changes into a richer ADR
type: decision
summary: Make the ADR the only record a finished change leaves.
area: docs
closed: "2026-11-01"
---

# Close changes into a richer ADR

## Context

Every finished change leaves its working papers behind: the proposal, the design, and one handoff per phase. This repo
has 17 archived changes and 67 Markdown files in `changes/archive/`. Nothing reads them. `status` skips the archive, the
docs tools skip it, and agents only see it if someone points them at a path. Most of what they say is process detail
that went stale the day the change closed.

At the same time the decision record is too thin. A finished change produces an ADR with Why, Problem, and Decision,
copied from the proposal. Everything learned during implementation stays in the handoffs and never reaches the record
people read: what the plan got wrong, which alternatives were rejected, what was left unresolved. The run-select
handoffs, for example, name two deviations and a known limit on resuming older runs. Its ADR mentions none of them.

Closing a change keeps everything and distills nothing. The rationale worth keeping is scattered across handoffs, and
the copy we keep is a folder nobody reads.

## Goals and non-goals

Make the ADR the single authoritative record of a closed change and distill findings. Non-goals: backfilling old ADRs or
keeping raw working papers.

## Decision

Make the ADR the only record a finished change leaves. Before a change closes, an agent reads the proposal, design, and
handoffs and writes a short close-out: the consequences, the alternatives considered, the implementation notes worth
keeping, and the follow-ups. A person reviews it while the working papers still exist. Closing the change then folds the
close-out into the ADR and deletes the change folder. Closing without a close-out takes an explicit override.

Delete the existing archive too. We will not backfill or enrich the ADRs already in `docs/decisions/`, and we will not
keep pointers back to the deleted papers. Old process notes are more likely stale than useful.

The rule after this change: if a fact matters after close, it belongs in the ADR or in the current docs. If it belongs
in neither, we do not keep it.

## Consequences

- The ADR is the only record a closed change leaves. Proposals, designs, and handoffs are deleted at close, and facts
  that live only there are gone once the change closes.
- Closing takes one more step: an agent writes `closeout.md` and a person reviews it before `good-vibes done`.
- ADRs written before this change have only Why, Problem, and Decision. They were not backfilled.
- `watch` cannot show phase or task position for a run whose change has closed, because the design no longer exists.

## Alternatives considered

- **The binary copies handoff sections into the ADR.** Rejected: it carries process noise forward instead of distilling
  it.
- **An agent expands the ADR after `done`.** Rejected: easy to skip, and the source papers are already gone by then.
- **Move the archive under `docs/`.** Rejected: it gives the docs root two meanings and does not make history easier to
  use.
- **Refuse to close when the change folder has uncommitted edits, or record the last commit in the ADR.** Dropped: old
  process notes are more likely stale than useful, so their loss is acceptable.
- **A separate flag for skipping the close-out.** Rejected: `--force` already covers the rare paths, and a second flag
  adds surface.

## Implementation notes

- `--force` closes without a close-out, but an incomplete close-out is refused even with `--force`. A half-written file
  is more likely a mistake than a choice.
- `check` does not validate `closeout.md`. `done` checks it at the moment it matters.
- `done` validates everything before the first write, so a refused close leaves the change folder intact.
- `StatusDone` is still a valid status so older proposals load, but nothing sets it anymore.
- A leftover `changes/archive/` folder is skipped by `List`, so older projects do not see it as a broken change.

## Follow-ups

- `docs/reference/commands.md`, `docs/concepts/orchestrated-runs.md`, `docs/guides/herdr.md`, and
  `docs/concepts/implement-sessions.md` were already flagged stale by earlier work. Re-check them against the code and
  bump `last_verified`.
- `docs/decisions/ci-check-snippet.md` lacks Why, Problem, and Decision sections, and `docs lint` warns about it.
