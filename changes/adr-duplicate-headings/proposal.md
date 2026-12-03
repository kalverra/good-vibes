---
slug: adr-duplicate-headings
status: implementing
created: "2026-12-03"
summary: Close folds a proposal section into the close-out section of the same name, so an ADR never carries a duplicate heading.
accepted_by:
    - adam
accepted_at: "2026-12-03T20:23:40Z"
area: changes
complexity: low
risk: low
---

# Keep a duplicate heading out of the ADR

## Context

`good-vibes done` builds an ADR from the proposal and the close-out. It copies the proposal's three standard sections,
then any other section the proposal has, then the close-out's five sections. It never checks whether two of them share a
heading.

The `fix-command` change shows what that costs. Its proposal had its own `## Alternatives considered`, and the close-out
adds one too. The ADR landed with both. `good-vibes fix` now runs the Markdown fixer on it and reports an unfixable
duplicate-heading error (MD024), so the `gv-fix` gate check fails on a file the change did not touch.

```mermaid
flowchart LR
  PROP[proposal: Context, Goals, Decision, Alternatives considered] --> ADR[ADR]
  CLOSE[close-out: Overview, Consequences, Alternatives considered, ...] --> ADR
  ADR --> DUP[two Alternatives considered headings]
```

This will happen again. `conventional-commits` is still open and its proposal has the same section. The close skill asks
the close-out to distil alternatives from the proposal, so authors who write one in the proposal are following the
grain.

## Goals and non-goals

Why now: the failure is mechanical, it already reached `main`, and each new ADR with an alternatives section in its
proposal repeats it. The failure surfaces later, in an unrelated gate, which makes it harder to trace.

Success looks like this:

- Close never writes an ADR with two sections under one heading.
- A proposal's alternatives are kept in the lasting record, not dropped.
- `fix-command`'s ADR passes the Markdown check.

Non-goals:

- Changing the proposal template. A proposal may keep its own alternatives section.
- Changing the close-out sections or their order.
- Teaching `fix` to merge headings. A repair with more than one right answer belongs in the writer, not in `fix`.

## Decision

When a proposal section has the same heading as a close-out section, close merges them into one section at the
close-out's position: the proposal's text first, then the close-out's. Any other duplicate heading stops `done` with a
message that names it, so a collision the merge rule does not cover still cannot reach the docs tree. The change also
merges the two sections already in `fix-command`'s ADR by hand.

### Before

```mermaid
flowchart LR
  PROP[proposal sections] --> ADR[ADR: all of them]
  CLOSE[close-out sections] --> ADR
```

### After

```mermaid
flowchart LR
  PROP[proposal sections] --> MERGE{same heading as a close-out section?}
  CLOSE[close-out sections] --> MERGE
  MERGE -->|yes| ONE[one section: proposal text, then close-out text]
  MERGE -->|no| KEEP[kept as is]
  ONE --> ADR[ADR]
  KEEP --> ADR
  ADR --> GUARD{any other duplicate?}
  GUARD -->|yes| STOP[done stops and names it]
```

Why this beats the alternatives:

- **Fail `done` on every collision.** It is safe but it blocks a person on a problem with one sensible answer. The merge
  keeps both sets of alternatives, and the stop covers the rest.
- **Drop the proposal's section.** It silently loses text the author chose to write.
- **Rename the proposal's section.** The new name is a guess, and the ADR would read as two lists of the same thing.
- **Reject the section in `check`.** A proposal with an alternatives section is fine on its own; the collision exists
  only at close.

`complexity` is low: one function in one package, a clear existing pattern, and no state or cross-package invariants.
`risk` is low: the blast radius is one generated document, which `git` can revert, and a unit test over rendered ADR
text pins the merge and the stop.
