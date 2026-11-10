---
slug: agent-access
status: implementing
created: "2026-11-06"
effort: medium
---

# Use good-vibes in repos without init

## Context

The good-vibes binary already runs in a repo that never ran `init`. Config falls back to embedded defaults, and missing
project files are skipped, so `propose`, `design`, `check`, and `done` work in a bare git repo. No test covers this
today. `implement` and the `docs` commands may assume the `init` layout; nobody has checked.

The instructions do not work the same way. The rules for writing a proposal, design, implementation, handoff, and
close-out live in skill files, and only `init` writes them. An agent in a bare repo can scaffold a proposal but has no
way to learn how to fill it. It may not even know the flow exists. Today the person must explain the whole process, or
copy skill files into the repo by hand.

`init` is also all-or-nothing. It writes the config, the `AGENTS.md` block, the Markdown lint config, the skills, the
changes and docs trees, and the runtime ignores. A repo that wants only the proposal and design loop must take the whole
layout or hand-pick files. The instructions already exist inside the binary as embedded templates, but the binary has no
way to hand them to an agent.

```mermaid
flowchart LR
  person[Person] --> agent[Agent]
  agent --> repo[Project repo]
  repo -.->|no init| empty[No flow instructions]
  binary[good-vibes binary] -.->|skills embedded, not exposed| empty
  empty --> guess[Agent guesses or person explains]
```

## Goals and non-goals

### Goals

- A person can say "use good-vibes to write a proposal for x" in any repo, and an agent can learn the flow from the
  binary and run it. The person names good-vibes once; the binary teaches the rest.
- Success test: in an empty git repo, a fresh agent given that one sentence and only the binary writes a proposal that
  passes `check`, and stops at the accept step for a person.
- After a one-time install, an agent recognizes the flow in every repo without being told.
- Repos get no new instructions, skills, or config unless their owners choose to add them.
- The embedded skill files stay the one source of truth. `init`, the on-demand guide, and the user-level install all
  read the same text, and the installed copy cannot go stale.
- The loop works from proposal through close-out in a bare repo, or the guide says exactly what a bare repo lacks.
- The no-init path stays tested, so a later change cannot quietly break it.

### Non-goals

- Changing or removing the repo-level `init` flow. Teams that want the full setup keep it.
- Changing what a repo that already ran `init` sees.
- Writing to a repo's `AGENTS.md` outside `init`.
- Building an MCP server.
- Duplicating the flow rules inside the generated proposal and design templates.
- Background updates. The user-level install changes only when the person runs the install command.
- Changing the default config, gates, or orchestrated-run behavior.
- A path table for every harness. Version one covers Claude Code and Codex, plus an explicit directory flag for the
  rest.

## Decision

Make the binary the source of the instructions, and offer two ways to reach them.

```mermaid
flowchart LR
  subgraph Before
    p1[Person] --> a1[Agent]
    a1 --> r1[Repo]
    r1 -.->|init only| s1[Skills in repo]
  end
```

```mermaid
flowchart LR
  subgraph After
    p2[Person] --> a2[Agent]
    a2 --> b2[good-vibes binary]
    b2 --> g2["guide (new)"]
    b2 --> sc2[propose, design, check, done]
    a2 --> u2["User-level stubs (new)"]
    u2 -.->|points to| g2
    g2 -.reads.-> e2[(Embedded skills)]
    sc2 --> r2[Repo: changes and ADR only]
  end
```

**The guide.** One command prints the five-step flow, and a per-step form prints the same skill an agent would get from
`init`. The root help names the guide as the agent entry point, and each scaffolding command prints a short next-step
hint. It installs nothing and works in any harness. Ship it first.

**The user-level install.** One command writes a small stub skill per flow step into the harness's user skill folder,
outside the repo. A stub holds only a name, a trigger description, and one instruction: run the guide for this step. The
stub gives discovery. The guide gives the content. Because the content always comes from the running binary, upgrading
the binary updates what agents read, and there is nothing to refresh or drift. A repo that already ran `init` keeps its
own skills; the guide tells the agent to prefer them when they exist.

Both paths render the embedded skills, so the flow text cannot drift between `init`, the guide, and the stubs.

This beats the alternatives:

- **Tell the agent each time.** It works today and costs the person a paragraph per session.
- **Repo-scoped `init` only.** It forces the full layout and instructions into a repo that wants neither.
- **A global instructions file with the whole flow.** It spends context in every session, needs a different file per
  harness, and still duplicates the skill text.
- **User-level skills with full copies.** They give discovery but go stale when the binary upgrades, and need an update
  command to fix.
- **Copying skill files by hand.** It works today, but the copies drift from the binary.
- **An MCP server.** It adds a protocol surface and per-harness config for what is already a command-line flow.
- **Self-contained generated templates.** It duplicates the rules in the artifacts and still does not solve discovery.

The effort is medium: two commands (the guide and the install), a small stub renderer, tests for the no-init loop, and
fixes for whatever the bare-repo check turns up. The flow and its artifacts do not change.
