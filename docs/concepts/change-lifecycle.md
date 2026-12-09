---
id: change-lifecycle
title: Change lifecycle
type: concept
summary: A change moves from a proposal through a design and a close-out to an ADR, the only record it leaves.
tags: [flow, changes]
covers:
  - internal/change
  - internal/check
  - internal/templates/files/proposal.md
  - internal/templates/files/design.md
---

# Change lifecycle

A change is one folder under `changes/`. It holds a proposal, a design, the phase handoffs, the run summary, and at the
end a close-out. The binary owns structure, status, and closing. People and agents own the prose. When a change closes,
its ADR is the only record it leaves; the folder is deleted.

## Overview

```mermaid
flowchart LR
  P[Propose] --> A[Accept]
  A --> D[Design]
  D --> I[Implement]
  I --> C[Close out]
  C --> ADR[ADR]
```

Each step leaves a file the next one reads, and the ADR keeps the decision after the folder is gone.

## Statuses

`proposal.md` front matter carries the status:

| Status | Meaning |
|---|---|
| proposed | Someone wrote the why and the problem |
| accepted | A person or team agreed to it |
| designed | The proposal and design are filled in and the TODO passes the grammar |
| implementing | A session started; unfinished tasks remain |
| done | Legacy. A closed change now has no folder |
| rejected | The change will not happen |

`good-vibes status` lists active changes. An orchestrated run works in `.good-vibes/worktrees/<slug>`, and that worktree
is the truth until the work lands. After the run, `status` keeps reading it (or the run's close state, once auto-close
deletes the change folder) until `good-vibes commit <slug> --merge` or `--checkout` lands the branch, so a finished run
does not drop to zero. It flags open reviews with `(reviews D/T)` or `(gate: unapproved)`.

When a run ends, the binary writes `changes/<slug>/summary.md`: outcome, totals, phase notes, gate result, and open
issues. It lands with the branch and gives the close-out its facts.

## Proposal front matter

A proposal is strict YAML front matter plus three sections: Context, Goals and non-goals, and Decision. `propose` writes
`slug`, `status`, and `created`; `accept` records who agreed and when. The optional keys declare relationships the flow
acts on. [Change files](../reference/change-files.md#proposal-front-matter) owns the syntax and the rules.

- `summary`: the ADR summary, in place of the Decision's first sentence.
- `depends_on`: changes that must close first; `implement` refuses to start while one is open.
- `tickets`: links to an external tracker; `status <slug>` prints them and `good-vibes ticket <slug>` fetches them.
- `amends`: the high-level docs the change may edit. Acceptance unlocks it; a proposed or rejected change unlocks
  nothing.
- `area`: the declared ADR area the decision joins at close.
- `replaces`: closed changes whose ADRs this one supersedes.
- `breaking`: one sentence on what a user must do by hand. `done` copies it into the ADR that release notes read.
- `complexity` and `risk`: an initial guess that routes workers, round budgets, and reviewers until the design rates
  each phase.

## Steps

1. **Propose.** `good-vibes propose <slug>` writes `proposal.md`. On a terminal it asks one plain question per section
   and writes each answer; rerunning it resumes the open questions. `--no-prompt` scaffolds only, for scripts and
   agents.
2. **Accept.** A person runs `good-vibes accept <slug> --by a,b`. It records who agreed and when, and refuses an
   unfilled section: a proposal whose core sections still hold only the template comment. With `flow.require_accept` on,
   `design` and `implement` refuse an unaccepted change.
3. **Design.** `good-vibes design <slug>` writes `design.md`. On a terminal the first run asks the Key decisions
   questions: the approach and what it rules out, what it touches and must not change, and how we will know it works
   beyond the tests. An agent fills that section only when it is empty. Run it again once the sections and the TODO hold
   real content; it validates and moves the status to `designed`, naming anything still empty.
4. **Implement.** `good-vibes implement <slug>` starts one harness session for the next phase, or, with
   `--style orchestrated`, a run in a linked worktree that leaves hidden checkpoints. See
   [implement sessions](implement-sessions.md) and [orchestrated runs](orchestrated-runs.md).
5. **Close out.** An orchestrated run writes `changes/<slug>/closeout.md` after the final gate. With auto-close on (the
   default) it folds the close-out into the ADR, deletes the change folder, and records a close checkpoint before
   landing. For a manual change, a disabled auto-close, or a failed close-out, the `gv-close` skill writes or fixes the
   file from the proposal, design, run summary, and handoffs. A manual change also runs its one docs pass here:
   `good-vibes docs impact --base <change base>` lists the docs the change touched and did not edit, and the skill
   records each verdict under `## Docs checked`. A run's summary already holds that section.
6. **Done.** When auto-close did not run, `good-vibes done <slug>` writes the ADR from the proposal and the close-out,
   moves each ADR the proposal `replaces` into its area's `replaced/` folder, and deletes `changes/<slug>/`, any
   leftover run worktree, the hidden checkpoint refs, and the local run branch once merged. Anything worth keeping must
   be in the ADR or `docs/` by then. It refuses while a task or review box is open, the latest run's final gate is
   unapproved, or the close-out is missing or incomplete; `--force` skips every refusal except an incomplete close-out.

### Lenses

A repo can add a [lens](../reference/config.md#lenses): its own section in proposals and designs. `propose` and `design`
write the sections for their stage, and `check` requires prose in each while the change is at that stage. A section that
holds only the guidance comment counts as empty; a one-line `Not relevant: why` passes. Later statuses are not checked,
so a new lens does not fail changes that already moved past its stage.

## The TODO contract

`design.md` ends with a `## TODO`. Each third-level heading is a phase and each checkbox is a task. Phases run in order,
and each should leave the repo green. [Change files](../reference/change-files.md#design-todo) owns the grammar, and
`good-vibes check` enforces it.

Give each phase one to three vertical tasks. A task is a working slice: behavior and its tests land together. Do not
write standalone "add tests" tasks or split one feature into layers.

A Docs task is optional. Put doc updates in the task that changes the behavior, including glossary and architecture
edits. Add a separate Docs task only when the rewrite needs its own session. `Docs: none (reason)` is valid; the binary
approves it without an agent turn.

An optional `## Reviews` section after `## TODO`, the reviews checklist, holds the binary's phase and final review
checkboxes. Agents never edit or tick them. `done` refuses to close while any `## TODO` or `## Reviews` box is open.

A `Parallel: <name>` line under adjacent phases lets them run at the same time; see
[parallel groups](../reference/change-files.md#parallel-groups) and
[orchestrated runs](orchestrated-runs.md#parallel-groups). `Complexity:` and `Risk:` lines rate a phase, and the
change's rating is the maximum across its phases; see
[the ratings](../reference/change-files.md#complexity-and-risk-ratings).

## Decisions

`done` copies the proposal's sections into the ADR in order, minus HTML hint comments, so the record never drifts from
what was agreed. It then appends the close-out's sections: Overview (with a Mermaid diagram of what shipped),
Consequences, Alternatives considered, Implementation notes, and Follow-ups. These carry what the work taught, which the
proposal could not know. A repeated heading fails the close with an error naming it, except that a heading the close-out
or run summary also writes merges into one section. A trailing `## Docs checked` comes last.

The ADR's id is `adr-<slug>`, so it cannot collide with a doc named after the change. `done` stamps `closed` with the
UTC date, copies `tickets`, area, and `breaking`, turns each `replaces` slug into an ADR id, and sets `builds_on` from
the `depends_on` changes whose ADRs exist. It stamps `touched` with the code directories the change modified and
`related` with the touched or checked living docs.

## Drafting a PR body

`good-vibes pr-body <slug>` prints a concise PR body from one change record: the ADR for a closed change, the proposal,
close-out, and run summary for an active one. It opens with links to the proposal, design, and ADR, then the intent, the
Overview diagrams, and the consequences, and ends with the provenance trailers. `good-vibes pr` pushes finished branches
and opens or updates pull requests with the same body, stacked bottom-to-top for dependent changes. The
[command reference](../reference/commands.md#good-vibes-pr-body) owns the flags and link rules.

## Closing a batch

`good-vibes done a b c` plans every slug before it writes anything. One refused change refuses the batch: the error
names each problem by slug, and no ADR is written, even for ready changes. A ready batch closes in dependency order, so
a partial failure leaves a dependency-respecting prefix closed. The error names what closed and what did not, and the
rerun is `done` on the rest. A dependency outside the batch never holds a close back.
