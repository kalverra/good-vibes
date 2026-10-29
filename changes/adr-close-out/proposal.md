---
slug: adr-close-out
status: proposed
created: 2026-10-29
---

# Close changes into a richer ADR

## Why

Every finished change leaves its working papers behind: the proposal, the design, and one handoff per phase. This repo
has 17 archived changes and 67 Markdown files in `changes/archive/`. Nothing reads them. `status` skips the archive, the
docs tools skip it, and agents only see it if someone points them at a path. Git keeps the same files anyway, so the
folder is a second copy of history that no workflow depends on.

At the same time the decision record is too thin. A finished change produces an ADR with Why, Problem, and Decision.
Everything learned during implementation — what the plan got wrong, which alternatives were rejected, what was left
unresolved — stays in the archive and never reaches the record people actually read. We keep a lot of low-value process
and lose the high-value rationale.

## Problem

The project has no clear answer to "what do we keep after a change closes?" Today the answer is "everything, in a folder
nobody reads." That costs storage and attention, makes `docs/` and `changes/` overlap in purpose, and invites a future
project to index stale history just to justify keeping it.

The durable knowledge is real, but it lives in the wrong place. A reader who wants to know why the system works this way
should not have to reconstruct it from phase handoffs. The ADR should carry the rationale, the consequences, and the
follow-ups. The working papers should stop at close.

## Decision

Make the ADR the only durable record of a finished change. At close, carry forward the parts worth keeping:
consequences, alternatives considered, implementation notes, and follow-ups. The proposal, design, and handoffs stop
being retained as a separate archive. Closing a change removes its working folder instead of moving it to
`changes/archive/`.

Remove the existing archive as well. Its content remains in git history, and the ADRs already written stay in
`docs/decisions/`. We will not move the archive under `docs/`; hiding history inside the living docs tree would make the
docs root mean two things without making the history any easier to use.

The rule after this change: if a fact matters after close, it belongs in the ADR or in the current docs. If it belongs
in neither, we do not keep it.
