---
id: adr-unfilled-change-files
title: Stop an unfilled proposal or design from moving forward
type: decision
summary: 'Treat every core section of the change files the way lens sections are already treated: a section that holds only its guidance comment, or a TODO that still matches the starter phase, is unfilled.'
area: changes
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - README.md
    - internal/change
    - internal/check
    - internal/cli
    - internal/docshape
    - internal/implement
    - internal/lens
    - internal/templates
    - internal/templates/files/skills/design
related:
    - agent-access
    - architecture
    - change-files
    - change-lifecycle
    - commands
    - getting-started
    - git-hooks
    - glossary
    - implement-sessions
closed: "2026-12-04"
---

# Stop an unfilled proposal or design from moving forward

## Context

`propose` and `design` scaffold files whose sections hold only guidance comments, and whose TODO holds a starter phase.
Nothing checks that anyone replaced them. In a scratch repo, a change with both files untouched went all the way:

1. `check <slug>` passed with an empty proposal.
2. `accept` recorded sign-off on it.
3. `design` marked it `designed` with the TODO still reading "Name the first phase / Describe the first task".
4. `implement --style orchestrated --print` planned a paid agent run against it.

A newcomer trying the flow hits this first, and it looks like the tool checks nothing. Lens sections already fail
`check` when they hold only a comment; the core sections do not. The `Next:` line after `propose` also prints a literal
`<slug>` instead of the change's slug.

```mermaid
flowchart LR
  P[propose: template] -->|check passes| A[accept]
  A --> D[design: template]
  D -->|marked designed| I[implement plans a run]
```

## Goals and non-goals

**Why now:** the team release invites people to try one change, and an empty change that sails through is the first
thing they would see.

**Success looks like:**

- `check` reports an error for any core proposal or design section that is still comment-only, and for a TODO that still
  holds the starter phase or task.
- `accept` refuses a proposal with unfilled sections, so a person never signs off on a blank page.
- `design` refuses to mark a change `designed` while its design is unfilled, and names the sections to fill.
- `implement` refuses an unfilled change through the same rule, with no extra code path.
- The `Next:` line after `propose` names the real slug.

**Non-goals:**

- Judging whether filled text is any good. That is the reviewer's and the person's job.
- Changing the templates or their guidance comments.

## Decision

Treat every core section of the change files the way lens sections are already treated: a section that holds only its
guidance comment, or a TODO that still matches the starter phase, is unfilled. `check` reports it, and `accept`,
`design`, and `implement` refuse to advance past it.

```mermaid
flowchart LR
  subgraph Before
    B1[template proposal] -->|passes| B2[accept, design, implement]
  end
  subgraph After
    A1[template proposal] --> A2{unfilled?}:::new
    A2 -->|yes: name the sections| A3[check fails, accept/design/implement refuse]:::new
    A2 -->|no| A4[accept, design, implement]
  end
  classDef new stroke-width:3px
```

**Why this way.** The lens rule already defines "unfilled" and is tested, so this widens one rule rather than adding a
second. Comparing the whole file to the template would miss a half-filled file. A minimum word count would reject a
short but real section and pass filler.

**Why `low` complexity.** It extends an existing, local rule to more sections and calls it from three commands that
already run `check`-style validation; no state or cross-package invariant changes.

**Why `low` risk.** A false positive blocks a command with a message naming the section, and unit tests on scaffolded
and filled fixtures cover both sides. Every active change in this repo is already filled, so `check` stays green here.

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

- **Easier:** A newcomer who runs the flow on untouched templates now sees what to fill instead of signing off on a
  blank page. `check` names each empty section, and `accept`, `design`, and `implement` stop with the same list.
- **Easier:** A template or rule change breaks a test rather than silently changing what counts as unfilled, because the
  starter strings and the rendered template are checked against each other.
- **Easier:** Lens gaps and core gaps flow through one `accept` and `design` message, so the author fixes them in one
  pass.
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
- **Fill fixtures by loosening the rule for tests.** Rejected: a skipped or weakened test hides the regression it is
  meant to catch. Fixtures are filled through shared helpers instead.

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
- The change-files reference gained a pointer to the commands reference for `implement`; the final fix added the
  matching sentence there and listed `architecture` and `readme` in the proposal's `amends` so the guarded-doc check
  accepted the high-level doc edits.

## Follow-ups

- Give `docs/decisions/release/build-version.md` a real summary. `good-vibes check` still warns that it is short, and
  that predates this change.
- Report TODO grammar and unfilled gaps together in one `design` or `implement` refusal, so an author sees everything to
  fix at once.

## Docs checked

- docs/concepts/implement-sessions.md — updated
- docs/guides/agent-access.md — still true: it describes the `Next:` hint lines after scaffolding and confirming, and
  the hint behavior is unchanged. The `propose` hint now prints the real slug, and the doc never claimed a literal
  `<slug>`. The design skill gained only a refusal sentence. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: it says `check` catches a broken proposal and malformed TODO, and the hook runs
  the same check. The new `unfilled` errors are more of the same, and `--fast` skips none of them.
  (claude@claude-sonnet-5-5)
