# Task 2 note

## Done

- Cut every surviving definition to three sentences or fewer, longest first. Conflict forecast, Hold, Follow-up,
  Managed copy, Blocker, Gate, Fence check, and Base sync lost the most.
- `GLOSSARY.md` is 2,940 words, down from 4,265, and still holds 87 terms.
- Kept every heading, every `_Avoid:_` line, and the intro's rule about adding and removing terms. Only the definition
  prose changed.
- Dropped config fallbacks, file layouts, lock rules, and edge cases. The owning concept and reference docs or the code
  comments still state those facts.

## Deviations

None.

## Open issues

- A few definitions gave up a clause that told them from a neighbor term: Follow-up no longer says it is not a blocking
  finding, and ADR no longer names its area folder. `Area`, the concepts, and the reference docs still state both. A
  reviewer should confirm no planner fact now lives nowhere.
- `docs lint` still warns that `ARCHITECTURE.md` has 907 prose words over its 700 cap. Phase 2's first task trims it.
- `rumdl` reflowed several paragraphs to the 120-column width. No words changed.

## Next-phase notes

- Glossary headings are stable, so links from `ARCHITECTURE.md`, the living docs, and ADRs still resolve.
- No glossary work remains. Phase 2 can start from the untouched `ARCHITECTURE.md`.

## Commit

docs(glossary): shorten every definition

The glossary had grown into a second manual, so a planner read past config fallbacks and edge cases to learn what a word
means. Each definition now says what the thing is and the one rule a planner needs, leaving the detail to the docs and
code comments that own it.
