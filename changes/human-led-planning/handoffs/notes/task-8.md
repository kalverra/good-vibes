# Task 8

## Done

- `ARCHITECTURE.md` now says people write the proposal and the design's Key decisions, and agents write the design's
  mechanics, handoffs, close-outs, and living docs. The Invariants paragraph names the split, and the ownership diagram
  gives people the proposal, Key decisions, and acceptance fields.
- `GLOSSARY.md` redefines **Planner** as the person or agent that writes a proposal or design.
- `README.md` shows the split in the flow diagram (a person answers the proposal's questions and sets Key decisions, an
  agent fills in the design), in the Propose and Design sections, and in the quickstart's `propose` line.

## Deviations

- Went past the named spots where the surrounding text would otherwise contradict the new split: the `ARCHITECTURE.md`
  Overview sentence and its `AGENT -->|design mechanics|` edge, the README intro sentence, the Core Philosophy bullets,
  and the flow diagram's `D3 --> I1` wiring after the Design step gained a node. Docs lint still passes.

## Open issues

- None from this task.

## Next-phase notes

- The repo's high-level docs now agree with the skills and the change-lifecycle concept. Any later wording change to the
  split should move through a proposal that amends `architecture`, `glossary`, and `readme` together.
- `README.md`'s quickstart still reads `design rate-limit-api # scaffold, then run again to validate design.md`. It stays
  accurate, but a later docs pass could mention the Key decisions questions there too.

## Commit

docs: describe who writes each planning file

People now write the proposal and the design's Key decisions, so the high-level docs must say so instead of naming
agents as the authors of every change file. The architecture, glossary, and README now describe the same split the
skills and the guided commands follow.
