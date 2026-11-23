# Task 6 notes

## Done

- Added a "Lenses" subsection under "Cross-cutting concerns" in `ARCHITECTURE.md` with a diagram of one lens feeding the
  scaffold, `check`, and the reviewer, handoff-reviewer, and final-reviewer prompts.
- Added `lens` to the "Storage and read models" code map, showing `config` feeding `lens` and `lens` feeding `cli` and
  `orchestrate`.

## Deviations

- The architecture doc caps each section at 10 prose lines. The new subsection heading and caption took the budget, so
  the existing Herdr paragraph was condensed from three wrapped lines to one without losing its main points.

## Open issues

None.

## Next-phase notes

None.

## Commit

Document lenses in the architecture

The repo now has a lens seam that feeds scaffolds, check, and reviewers, but the architecture doc still described only
the fixed section lists and the review context files. The doc now shows lens loading and where it plugs in.
