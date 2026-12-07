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
budget:
  max_spans_per_100_lines: 65
  reason: The lifecycle names each proposal and ADR front matter field, and the new summary, tickets, builds_on, and closed fields carry it past the concept span cap.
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
| done | Set by older versions of done; a closed change now has no folder |
| rejected | The change will not happen |

`good-vibes status` lists active changes. A leftover archive folder from an older version is skipped.

An orchestrated run works in `.good-vibes/worktrees/<slug>`. After the run finishes, `status` keeps reading that
worktree (or the run's close state once auto-close deletes the change folder) until its work lands in the main checkout,
so a completed run does not drop back to zero before `good-vibes commit <slug> --merge` or `--checkout`. It also flags
open reviews with `(reviews D/T)` or `(gate: unapproved)`, and `status <slug>` prints `reviews: D/T passed` when
`## Reviews` is present, alongside the final gate's stage, the close state, and the path to the run summary.

When an orchestrated run ends, the binary writes `changes/<slug>/summary.md` with the outcome, totals, phase notes, gate
result, and open issues. The summary lands with the branch and gives the close-out its facts.

## Proposal front matter

A proposal is strict YAML front matter plus three sections: Context, Goals and non-goals, and Decision. `propose` writes
`slug`, `status`, and `created`; `accept` records who agreed and when. The optional keys declare relationships the flow
acts on, and each can be edited by hand at any point:

- **`summary`** sets the ADR summary. `done` prefers it over the Decision section's first sentence, and `check` applies
  the same sentence rules lint applies to a doc summary. See
  [the field reference](../reference/change-files.md#summary).
- **`depends_on`** names the changes that must close first. `implement` refuses to start while a dependency is open. The
  gate reads the main checkout, so closing a dependency there unblocks a resume even though a run worktree still holds
  the old copy.
- **`tickets`** links the change to issues in an external tracker. `status <slug>` prints the links, and
  `good-vibes ticket <slug>` fetches each one; `check` warns when a linked system has no fetch command.
- **`amends`** declares the high-level docs the change may edit. A person accepts the edit when they accept the change:
  a proposed or rejected change unlocks nothing, even with `flow.require_accept` off.
- **`area`** names the declared [ADR area](../reference/change-files.md#area) the decision joins when the change closes.
  The close area check and `check` both reject a missing or undeclared name.
- **`replaces`** lists closed changes whose ADRs this one supersedes. When the change closes, each slug becomes the
  `adr-<slug>` id the ADR carries, and the docs maps mark the old ADRs replaced. See
  [the field reference](../reference/change-files.md#replaces).
- **`breaking`** marks a user-visible break and says what to do about it. `propose --breaking` writes it, `check`
  applies the summary sentence rule, and `done` copies it into the ADR that release notes read. See
  [the field reference](../reference/change-files.md#breaking).
- **`complexity`** and **`risk`** rate the change's implementation difficulty and blast radius (`low`, `medium`, or
  `high`) as an initial guess before the design rates each phase. `implement.complexity` and `implement.risk` use them
  to route workers, round budgets, reviewers, and review cadence.

See [change files](../reference/change-files.md#proposal-front-matter) for the field list, the exact syntax of each
list, and the rules check and implement enforce on them.

## Steps

1. **Propose.** `good-vibes propose <slug>` writes the template. On a terminal it then asks one plain question per
   section, each with a short example, and writes the answer before showing the next question. Rerunning it on a
   proposed change resumes the open questions, including the area, amends, and depends-on pickers; prose written by hand
   counts as an answer. `--depends-on` records changes that must finish first, `--ticket` records tracker links, and
   `--amends` declares the high-level docs the change may edit. `--no-prompt` scaffolds only, for scripts and agents.
2. **Accept.** `good-vibes accept <slug> --by a,b [--in <url>]` records who agreed and when, plus where the review lives
   when there is a link. It refuses a proposal whose Context, Goals and non-goals, or Decision still holds only the
   template comment, or whose proposal lens section is empty. With `flow.require_accept` on, `design` and `implement`
   refuse an unaccepted change.
3. **Design.** `good-vibes design <slug>` writes the template. On a terminal the first run then asks the Key decisions
   questions and writes each answer: what approach a person chose and what it rules out, which parts of the system it
   touches and what must not change, and how we will know it works beyond the tests. An agent fills the section only
   when it is empty. Run it again once the design sections hold prose and the TODO section has real phases; it asks any
   Key decisions question still open before it validates, then moves the status to `designed`. It refuses to advance
   while a proposal or design core section is empty, a design lens section has no prose, or TODO still holds the starter
   phase, and names each one. `--no-prompt` scaffolds or validates only, for scripts and agents.
4. **Implement.** `good-vibes implement <slug>` starts one harness session for the next phase. The prompt carries the
   proposal, the design, the latest handoff, and that phase's tasks. Manual runs work the phases in order and edit only
   the docs a task names. Orchestrated runs work in a linked worktree and leave hidden checkpoints; see
   [orchestrated runs](orchestrated-runs.md#worktree-and-main-tree) for landing the branch.
5. **Close out.** An orchestrated run writes `changes/<slug>/closeout.md` at the end of the run and, with auto-close on
   (the default), folds it into the decision ADR, refreshes any existing docs index, deletes the change folder, and
   records a close checkpoint before landing. See [close-out](orchestrated-runs.md#close-out). For a manual change,
   disabled auto-close, or a failed close-out, the `gv-close` skill reads the proposal, design, run summary when one
   exists, and handoffs, then writes or fixes `changes/<slug>/closeout.md`, starting with an Overview Mermaid diagram of
   what shipped. A manual change runs its one docs pass here: `good-vibes docs impact --base <change base>` lists the
   docs the change touched and did not edit, and the skill updates the stale ones and records each verdict under
   `## Docs checked`. A run's summary already holds that section. Either one is carried into the ADR, so the close-out
   mentions a doc only when a judgment needs explaining.
6. **Done.** When a change was not auto-closed during an orchestrated run, `good-vibes done <slug>` writes the decision
   ADR from the proposal and the close-out: `docs/decisions/<slug>.md` with no declared areas, or
   `docs/decisions/<area>/<slug>.md` once `docs.areas` declares one. It moves each ADR the proposal's `replaces` names
   into its area's `replaced/` folder, refreshes any existing docs index, then deletes `changes/<slug>/`. It also
   removes any leftover run worktree under `.good-vibes/worktrees/<slug>`, deletes the change's hidden
   `refs/good-vibes/<slug>/*` checkpoint refs, and deletes the local run branch when it is already merged into the
   current branch. Anything worth keeping must be in the ADR or `docs/` by then. Pass several slugs to close a batch:
   `done` checks every change before it writes anything, refuses the whole batch when one is not ready, and closes a
   ready batch in dependency order. `--force` skips the area, unfinished-task, open-review, missing close-out,
   existing-ADR, and final-gate checks; an incomplete close-out is still refused.

### Lenses

A repo can add a [lens](../reference/config.md#lenses) that asks for its own section in proposals and designs. `propose`
writes every proposal-stage lens section and `design` writes every design-stage lens section. `good-vibes check`
requires the section to be filled while the change is at the stage that writes it: a proposed change needs prose in
every proposal lens section, and an accepted or designed change needs prose in every design lens section. A section that
holds only the guidance comment counts as empty. A one-line `Not relevant: why` passes. Later statuses are not checked,
so adding a lens does not fail changes that already moved past its stage. A guidance file that fails to load is one
finding on `good-vibes.toml`, not one per change.

## The TODO contract

`design.md` ends with a `## TODO` section. Each third-level heading is a phase and each checkbox is a task. Phases run
in order, and each phase should leave the repo green.

Give each phase 1–3 vertical tasks. A task is a working slice: behavior and its tests land together. Do not write
standalone "add tests" tasks or split one feature into horizontal layers like types, helpers, wiring, and tests.

A Docs task is optional. Put doc updates in the task that changes the behavior, including glossary and architecture
edits. Add a separate Docs task only when the rewrite is large enough to need its own session, such as restructuring a
concept doc. `Docs: none (reason)` is still valid and the binary approves it without an agent turn, but a phase with no
doc work can leave the task out.

An optional `## Reviews` section after `## TODO` holds binary-owned checkboxes for phase and final reviews
(`- [ ] Phase <N> review: <reviewer>` and `- [ ] Final review: <reviewer>`). The binary seeds and ticks them during
orchestrated runs; agents never edit or tick them. `good-vibes check` validates the section's syntax, errors when
`status: done` leaves any `## TODO` or `## Reviews` box open, and warns when all tasks are checked while reviews remain
open. `good-vibes done` refuses to close a change with open `## Reviews` boxes (unless `--force` is passed) or an
unapproved final gate on its latest run, and `good-vibes implement` refuses to recommend `done` while open reviews
remain.

`good-vibes check` enforces the [TODO grammar](../reference/change-files.md#design-todo). `good-vibes done` refuses to
close a change while any task is unchecked, unless `--force` is passed.

### Parallel groups

A `Parallel: <name>` line under a phase heading joins that phase to a parallel group: phases that depend only on the
work before the group, not on each other. A group needs at least two phases, and its phases must be next to each other;
a second run of phases needs its own name. A TODO with no `Parallel:` lines runs every phase in order.

### Complexity and risk ratings

`Complexity: <level> (<reason>)` and `Risk: <level> (<reason>)` lines under a phase heading rate that phase on two axes
(`low`, `medium`, or `high`). Complexity measures agent failure modes and reasoning depth so `implement.complexity` can
pick the worker and round budget; risk measures blast radius and automated verification coverage so `implement.risk` can
pick reviewers, review cadence, and final-gate overrides. Design-level ratings before Phase 1 are rejected, and the
change's overall rating is the maximum across its phases per axis (falling back to the proposal only when no phase rates
that axis).

See [change files](../reference/change-files.md#complexity-and-risk-ratings) for the three levels on each axis.

## Decisions

`done` copies the proposal's Context, Goals and non-goals, and Decision sections into the ADR, plus any other proposal
section such as a lens after them in document order, so the decision record never drifts from what was agreed. It drops
HTML hint comments from every copied proposal section, so scaffold and lens guidance never reaches the record. When a
proposal section's heading matches one the close-out or run summary will write, the close merges them into one section
at that later position, with the proposal's text first; a heading that repeats any other way fails the close with an
error naming the heading and the proposal file. It then appends the close-out's sections: Overview, Consequences,
Alternatives considered, Implementation notes, and Follow-ups. These carry what the work taught, which the proposal
could not know. Overview must include a Mermaid diagram showing what shipped; the remaining sections must exist and have
content, where "None." is enough. A run summary or close-out ending in `## Docs checked` adds that section last, so the
ADR keeps what the final gate or the session docs pass judged about the docs the change touched. `done` refuses to close
without a close-out unless `--force` is passed, and then writes only the proposal's sections. The ADR's summary is the
proposal's [`summary`](../reference/change-files.md#summary) when set, else the first sentence of Decision. Its doc id
is `adr-<slug>`, so it cannot collide with a doc named after the change; `done` refuses to run when that id is already
taken. `done` also stamps `closed` with the UTC close date, copies the proposal's `tickets`, and sets `builds_on` from
the `depends_on` changes whose ADRs already exist. It stamps `touched` with the code directories the change modified
(from the latest run's diff, falling back to handoff `Files touched` bullets) and `related` with the ids of touched or
checked living docs. It copies the proposal's area and `breaking` note onto the ADR and turns each `replaces` slug into
the `adr-<slug>` id of the ADR it supersedes.

## Drafting a PR body

`good-vibes pr-body <slug>` writes a concise Markdown PR body to stdout, and `good-vibes pr` renders the same body for
the pushed branch. Both read one change record: a closed change's record comes from its ADR, and an active change's
comes from the proposal, plus the close-out and run summary when they exist. The output opens with a line of links to
the proposal, design, and ADR, then distills the intent, leads the Changes section with up to two Mermaid diagrams from
Overview (falling back to Decision when Overview has none) followed by concise bullets or collapsed detail blocks from
Consequences (without a Touched areas block), lists trade-offs in Notes when present, and closes with the provenance
trailer block (`Change`, `ADR`, and `Ticket`) that a `PR_BODY` squash merge writes into the commit message.

When a GitHub repository URL is resolved—directly from the configured remote (defaulting to origin, override with
`--remote`), by resolving an SSH host alias via `ssh -G`, or via `gh repo view`—each link points at the live copy on the
default branch when that branch holds the file, so later edits and a squash merge keep it current. A file that exists
only in history—the proposal and design after `done` deletes them—gets a pinned link to the last commit that still held
that path. `pr-body` reads the default branch from the locally cached remote HEAD and never contacts the network, while
`pr` may also ask the remote. Without a GitHub URL, `pr-body` falls back to repo-relative paths for files still on disk.
See the [commands reference](../reference/commands.md) for flags.

To push finished branches and open or update pull requests directly, run `good-vibes pr <slug...>` (or
`good-vibes pr --all` for every unmerged finished run). `pr` reads the same record as `pr-body` at the pushed branch for
the title and body (omitting the doc links rather than emitting relative links if no GitHub URL resolves), opens drafts
by default, orders dependent changes bottom-to-top into a stack, and deletes checkpoint refs while keeping the local
branch.

After merging a run into a feature branch, `good-vibes pr <slug> --current` pushes the checked-out branch and opens its
pull request against the default branch. The landing screen offers the same step right after a merge.

## Closing a batch

`good-vibes done a b c` plans every slug before it writes anything. A refused batch names each problem by slug, leaves
every folder in place, and writes no ADR, including for the changes in the batch that were ready. A ready batch closes
in dependency order: each change follows the changes its `depends_on` names inside the batch, and unrelated changes keep
the order you gave them. A dependency outside the batch never holds a close back, because it is either met or waiting on
its own.

The order is there for partial failure. If a write fails halfway, the changes already closed are a dependency-respecting
prefix, and the error names what closed and what did not, so the rerun is `done` on the rest. A cleanup failure after a
close is reported the same way and does not undo the close: the rest of the batch still closes and the command exits
non-zero with the list.
