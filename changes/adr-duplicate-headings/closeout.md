# Close-out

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
