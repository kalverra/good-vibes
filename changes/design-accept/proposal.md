---
slug: design-accept
status: proposed
created: 2026-11-13
complexity: medium
risk: medium
---

# Accept the design before it is implemented

## Context

A proposal has a gate: a person runs `good-vibes accept`, and with `flow.require_accept` on, `design` and `implement`
refuse until they do. A design has no gate. `designed` means only that the TODO section parses. The moment it parses,
`implement` will run it.

That is backward on cost. The proposal asks "is this worth building", and a mistake there is cheap to fix. The design is
the contract every worker and reviewer follows. A wrong seam, a missing phase, or a bad effort rating there costs a
whole run. On a team, the design is also where people most want to weigh in. Today, implementing is allowed before
anyone has read the design.

```mermaid
flowchart LR
  P[proposed] -->|person accepts| A[accepted]
  A --> D[designed<br/>TODO parses]
  D -->|no gate| I[implementing]
```

## Goals and non-goals

**Why now:** proposals and designs are meant to be the main place where people and agents work together. The step that
matters most has no checkpoint. Stage PRs in `review-prs` also need a design status to attach to.

**Success looks like:**

- A person accepts a design the same way they accept a proposal, and the record shows who, when, and where it was
  reviewed.
- With `flow.require_accept` on, `implement` refuses a design nobody accepted, and the error names the command to run.
- Editing an accepted design's TODO after acceptance is visible: `check` or `status` says the design changed since it
  was accepted.
- `status`, `status --json`, and the panel show the new state.
- A solo project with `flow.require_accept` off works exactly as today.

**Non-goals:**

- Blocking design work on anything other than an accepted proposal, as today.
- Reviewing designs with agents. That is `doc-review`.
- GitHub or any other review host. That is `review-prs`.
- Re-accepting after every typo. The design decides what counts as a change that needs a new acceptance.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BD[designed] --> BI[implementing]
  end
  subgraph After
    AD[designed] -->|person accepts design| AA[design accepted]:::new
    AA --> AI[implementing]
  end
  classDef new stroke-width:3px
```

Add a design acceptance step, recorded like the proposal's and enforced by the same `flow.require_accept` switch. The
record also notes what it accepted, so a later edit to the TODO can be spotted. Agents still leave acceptance to a
person.

**Why this way.** Reusing the proposal's accept pattern and switch means no new concept to learn and one setting for
teams that want gates. A separate opt-in switch for designs was the alternative; it adds a knob most teams would set the
same way. Leaving designs ungated keeps the costliest mistake unchecked.

**Why `medium`.** It adds a state to the lifecycle that `status`, `check`, `implement`, resume, the JSON feed, the
panel, the skills, and the docs all read. The logic is simple, but the implementer must find and update every reader
without breaking existing changes that are already `designed` or `implementing`.
