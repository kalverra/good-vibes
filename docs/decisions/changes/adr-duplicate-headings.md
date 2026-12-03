---
id: adr-adr-duplicate-headings
title: Keep a duplicate heading out of the ADR
type: decision
summary: Close folds a proposal section into the close-out section of the same name, so an ADR never carries a duplicate heading.
area: changes
touched:
    - internal/change
related:
    - change-lifecycle
    - commands
closed: "2026-12-03"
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

## Overview

Close now compares headings before it writes an ADR. A proposal section that names a section the close-out or run
summary will write is held back and merged into that later section, proposal text first. Any other repeated heading
stops the close before the ADR is written.

```mermaid
flowchart TD
  P[proposal: standard sections and other ## sections] --> Q{same heading as a close-out or Docs checked section?}
  C[close-out sections supplied] --> Q
  D[summary Docs checked] --> Q
  Q -->|yes| H[hold the text by lowercase heading]
  H --> M[one section at the later position: proposal text, then close-out text]
  Q -->|no| K[keep the section at its own position]
  M --> G{any heading still appears twice?}
  K --> G
  G -->|yes| E[done stops, names the heading and proposal.md]
  G -->|no| A[ADR written]
```

The `fix-command` ADR now has one `Alternatives considered` section: the proposal's restored alternatives first, the
close-out's after them, under the close-out's canonical heading.

## Consequences

- **Easier:** Closing a proposal that has its own `Alternatives considered`, `Overview`, or other close-out section. The
  ADR gets one section instead of a duplicate that fails the Markdown fixer in an unrelated gate.
- **Easier:** Keeping the lasting record complete. The proposal's alternatives survive in the ADR instead of being
  dropped or renamed by guesswork.
- **Harder:** A proposal with two copies of one extra heading used to close and now stops with an error. The fix is a
  rename, and the error names the heading and `proposal.md`.
- **Harder:** A merged section can read as two blocks, because the proposal and close-out wrote about the decision at
  different times and may repeat an item.
- **Revisit:** Whether the merge should also tidy repeated items, or leave that to the next editor. Today it keeps both
  lists untouched.

## Alternatives considered

- **Fail `done` on every collision.** Safe, but it blocks a person on a problem with one sensible answer. The merge
  keeps both sets of text, and the stop still covers duplicates the merge does not handle.
- **Drop the proposal's section.** It silently loses text the author chose to write.
- **Rename the proposal's section.** The new name is a guess, and the ADR reads as two lists of the same thing.
- **Reject the section in `check`.** A proposal with an alternatives section is valid on its own; the collision exists
  only at close.
- **Merge inside `docs.RenderDecision`.** It cannot tell which entries came from the proposal, and the merged section's
  position depends on that.
- **Make the guard a skippable close check.** A duplicate heading is never intended, so `--force` has nothing to skip.
  The guard is a plain error, like the missing-section error beside it.

## Implementation notes

- The hand-merge task assumed `fix-command`'s ADR still held two sections. By then an earlier commit had deleted the
  proposal's four alternatives bullets and another had renamed the close-out section to `Implementation alternatives`.
  The work restored the proposal text from git history and merged it under the close-out's canonical heading, dropping
  no line.
- Joining two lists with a blank line is MD076, so `mergeHeld` joins list bodies with a single newline. The list check
  skips indented continuation lines, so a wrapped last bullet still counts as a list ending; a test pins that join.
- A merged section whose proposal body is only hint comments keeps the close-out text alone, with no leading blank line.
- The guard compares headings without case and covers the level-two sections the ADR writes. The merge leaves `###`
  subsections inside a held body as written.

## Follow-ups

- Review the merged `Alternatives considered` section in `docs/decisions/docs/fix-command.md` for items the proposal and
  close-out both state, and collapse any repeats in one edit.
- Propose a small change if merged alternatives should be deduplicated automatically; today the merge deliberately keeps
  every line from both sources.
