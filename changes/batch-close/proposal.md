---
slug: batch-close
status: implementing
created: "2026-11-13"
effort: medium
---

# Draft close-outs during the run and close changes together

## Context

After a batch lands, each change still needs its close-out. Today that is a separate agent session per change: run the
`close` skill, which reads the proposal, design, summary, and every handoff, then writes `closeout.md`. A person reviews
it, then runs `good-vibes done <slug>`. For four changes that is four agent sessions, four reviews, and four `done`
commands, and `done` takes one slug.

The run already has everything a close-out needs. It wrote the handoffs and the summary, and its final gate reviewed the
whole change. Starting a fresh session later to re-read all of it costs time and money and needs a person to kick it
off.

The landing screen also points the wrong way. After landing it prints `next: good-vibes close <slug>`, but there is no
`close` command. `close` is a skill.

```mermaid
flowchart LR
  L[runs land] --> S1[close session A] --> R1[review A] --> D1[done A]
  L --> S2[close session B] --> R2[review B] --> D2[done B]
  L --> S3[close session C] --> R3[review C] --> D3[done C]
```

## Goals and non-goals

**Why now:** once runs and landing are batched, closing is the last per-change chore. It is also where a person's
attention is most worth saving: their time should go to reading close-outs, not starting sessions.

**Success looks like:**

- A finished run leaves a drafted `closeout.md` in the change folder, written by an agent at the end of the run.
- The person's job is to read and edit the drafts. No extra session is needed for a change that ran.
- `done` closes several changes in one command, in dependency order, and refuses the whole batch up front if any one is
  not ready, naming why.
- After landing, the next-step hint names a command or skill that exists.
- The `close` skill still works for a change that did not run, or to redo a draft.

**Non-goals:**

- Closing without a person. A person still reviews every close-out before `done`.
- Changing what a close-out contains or how `done` builds the ADR.
- Turning the `close` skill into a command.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BL[run lands] --> BS[new close session]
    BS --> BR[person reviews] --> BD[done one slug]
  end
  subgraph After
    AR[run end:<br/>draft close-out]:::new --> AL[run lands]
    AL --> AP[person reviews drafts]
    AP --> AD[done several slugs]:::new
  end
  classDef new stroke-width:3px
```

Add one agent turn after the final gate approves. It follows the same rules as the `close` skill and writes the draft
into the change folder, so it lands with the branch. Config can turn the turn off or pick its model. `done` accepts
several slugs and checks every one before it touches any. The landing hint points at the review and `done`.

**Why this way.** Drafting in the run reuses context the run already paid for and needs no person to start it. Having
the binary write the close-out from templates would lose the judgment the close-out exists for. Leaving drafting to a
later session keeps today's cost. Batching `done` is cheap and removes repetition without changing its checks.

**Why `medium`.** It adds a step to the run loop after the final gate, with resume, usage, and checkpoint effects, and
changes `done` to validate a set before acting. The patterns exist; the implementer must keep resume and replay
deterministic across a new turn.
