# Close-out

## Overview

A scaffolded change no longer advances on empty guidance. The same rule that already caught an unfilled lens section now
covers every core proposal and design section and the starter TODO, and one shared error stops `check`, `accept`,
`design`, and `implement`.

```mermaid
flowchart LR
  subgraph Before
    B1[propose: template files] -->|check passes| B2[accept]
    B2 --> B3[design marked designed]
    B3 --> B4[implement plans a run]
  end
  subgraph After
    A1[propose: template files] --> A2{unfilled?}:::new
    A2 -->|yes| A3[check reports it, accept/design/implement refuse and name the sections]:::new
    A2 -->|no| A4[accept, design, implement proceed]
    A5[propose Next: line] --> A6[names the real slug]:::new
  end
  classDef new stroke-width:3px
```

`docshape.Empty` is now the one definition of "comment-only": `lens`, `Proposal.UnfilledSections`, and
`Design.UnfilledSections` all call it. `docshape.StarterPhase` and `docshape.StarterTask` pin the scaffold text, and a
`templates_test` case renders the design template and asserts its TODO holds exactly those strings, so a template edit
cannot drift from the rule. `change.UnfilledError` renders the shared refusal.

## Consequences

- **Easier:** A newcomer who runs the flow on untouched templates now sees what to fill instead of signing off on a blank
  page. `check` names each empty section, and `accept`, `design`, and `implement` stop with the same list.
- **Easier:** A template or rule change breaks a test rather than silently changing what counts as unfilled, because the
  starter strings and the rendered template are checked against each other.
- **Easier:** Lens gaps and core gaps flow through one `accept` and `design` message, so the author fixes them in one pass.
- **Harder:** Test fixtures that scaffold a change and confirm it at once must fill it first; CLI and implement tests do
  that through `fillChange`, `fillProposal`, and `fillDesign`.
- **Harder:** A late-stage change whose section was left comment-only now fails `check` where it used to pass.
- **Revisit:** The rule catches only guidance comments and the exact starter text. Visible filler still passes, and that
  is deliberate; quality is the reviewer's and the person's job.
- **Revisit:** `design` and `implement` report a TODO grammar error before an unfilled gap, so an author can fix one and
  discover the other on the next run.

## Alternatives considered

- **Compare the whole file to a fresh render of the template.** Rejected: it misses a half-filled file, and the render
  depends on lenses and front matter that change after scaffolding.
- **Require a minimum word count.** Rejected: it rejects a short but real section and passes filler.
- **Use a marker the author deletes.** Rejected: a forgotten marker blocks a filled change, and a deleted one passes an
  empty change.
- **Report unfilled sections only from `check`.** Rejected: the scratch-repo walk showed `check` is easy to skip. The
  three advancing commands now refuse through the same rule.
- **Give each command its own emptiness check.** Rejected: three copies of "holds only comments" would drift. The rule
  lives in `change` and `docshape`, next to the types it reads.
- **Fill fixtures by loosening the rule for tests.** Rejected: a skipped or weakened test hides the regression it is meant
  to catch. Fixtures are filled through shared helpers instead.

## Implementation notes

- The design put CLI fixture filling in task 2. The new check rule failed six CLI tests as soon as it landed, so
  `fillProposal` and `fillDesign` were added in task 1 to keep the tree green. Task 2 added `fillChange` for whole
  fixtures and `fillSections` for a lens test that must leave one gap open.
- The design did not fix the order between the TODO grammar check and the unfilled check in `design` and `implement`.
  Grammar still runs first. Existing bad-TODO tests stay focused, at the cost of two passes for an author with both
  problems.
- `implement.Validate` checks core sections and the starter TODO but not lens gaps: it has no project directory to load
  the lens set from. A change can only reach `designed` through `design`, which does check lenses.
- A phase really named "Name the first phase", or a task reading exactly "Describe the first task", is refused as a
  starter. The refusal message names the TODO, and the case is unlikely.
- Each of `Inspect`, `InspectResume`, `Prepare`, `--print`, and the start screen passes through `implement.Validate`, so
  the refusal needed no separate code path.
- The change-files reference gained a pointer to the commands reference for `implement`; the final fix added the matching
  sentence there and listed `architecture` and `readme` in the proposal's `amends` so the guarded-doc check accepted the
  high-level doc edits.

## Follow-ups

- Give `docs/decisions/release/build-version.md` a real summary. `good-vibes check` still warns that it is short, and that
  predates this change.
- Report TODO grammar and unfilled gaps together in one `design` or `implement` refusal, so an author sees everything to
  fix at once.
