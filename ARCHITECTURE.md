---
id: architecture
title: Architecture
type: architecture
summary: The system's parts, their boundaries, and the rules that hold across them.
tags: [architecture]
---

# Architecture

## Overview

A person and an agent move a change from a proposal to an ADR. The binary owns the structure, the checks, and the
records; people write the proposal and the design's Key decisions, and agents write the design's mechanics and the later
prose.

```mermaid
flowchart LR
  PERSON[person] -->|propose, accept| CHANGE[change folder]
  AGENT[agent] -->|design mechanics| CHANGE
  CHANGE -->|implement| RUN[session or orchestrated run]
  RUN -->|verify, review, checkpoint| WT[run worktree]
  WT -->|auto-close| ADR[ADR in docs/decisions]
  ADR -->|ship| MAIN[main checkout]
  ADR -->|ship| PR[pull request]
  WT -.->|manual: ship, docs, done| MAIN
```

## Code map

The binary is one Go module. Layers point downward: entry points call flow and checks, flow and checks call storage, and
orchestration calls harness adapters. A package never imports upward.

### Entry and flow

```mermaid
flowchart TD
  CMD[cmd/good-vibes] --> CLI[cli: parse flags, call, print]
  CLI --> SHIP[ship: Ship recipe, landing recovery, ship state]
  SHIP --> ORCH
  TUI[tui: drafts, dashboard, and ship's landing screen] --> SHIP
  CLI --> FLOW[change: lifecycle and TODO grammar]
  CLI --> CHECK[check: flow rules and doc guards]
  CLI --> FIX[fix: mechanical and derived rewrites]
  CLI --> IMPL[implement: session prompt and pre-checks]
  CLI --> ORCH[orchestrate: plans and run loop]
  CLI --> CLOSING[closing: close checks, ADR, close state]
  CLI --> PUB[publish: push, PR, stack,<br/>and forge links: repo URL, permalinks]
  CLI --> UPG[upgrade: latest release read, daily cache, notice gate]
  TPL[templates: embedded files and skills] --> CLI
  INT[interview: plain questions and answer fills] --> CLI
  INT --> TPL
  CONS[consult: brief, notes path, edit guard] --> CLI
  CONS --> DOCS
  CONS --> GITX[gitx: git and worktrees]
  CHECK --> DOCS[docs: tree, lint, index, and the ADR record]
  CHECK --> GENR[docs/generated: marked regions]
  FIX --> DOCS
  FIX --> GENR
  GENR --> DOCS
  IMPL --> FLOW
  CLOSING --> FLOW
  CLOSING --> DOCS
```

`cli` parses arguments, calls one package, and prints; `check` and `implement` hold shared judgments; `check` reports
and stays read-only while `fix` is the one command that rewrites derived and mechanical files; `orchestrate` owns start
and resume plans; `publish` pushes branches and opens pull requests, and answers forge link questions (repo URL,
permalinks). `ship` owns the Ship recipe and the landing: it resyncs a done run with its base, replays the branch, runs
the policy recipe, lands a branch by hand for `commit --merge` and `--checkout`, recovers from a stale change, a dirty
tree, or a merge conflict, and saves ship state. `tui` renders the landing screen over `ship`'s model; `cli` holds no
landing state and only builds the adapters. `implement` runs the merged readiness pre-checks before it marks a change
implementing or resolves a harness, and `orchestrate` repeats the pre-checks opted into `each_turn` before each worker
turn. `closing` owns a change's close: the check table, the ADR, the docs index refresh, and the close state. `cli` and
`orchestrate` both call it, so `good-vibes done` and auto-close follow one recipe. `docs` owns the ADR record that
`check`, `change`, and `cli` ask for. `upgrade` is the one unasked network read: opt-out, background, fails closed.

### Orchestration and adapters

```mermaid
flowchart TD
  ORCH[orchestrate: plans, drafts, run record, lanes, rounds, blockers, final gate] --> GATE[gate: fixes, checks, changed-file guard]
  ORCH --> CLOSING[closing: close checks, ADR, close state]
  ORCH --> HARNESS[harness: one request shape]
  HARNESS --> CL[Claude]
  HARNESS --> OC[OpenCode]
  HARNESS --> AGY[agy]
  HARNESS --> GEN[generic]
  ORCH --> RUNNER[runner: host turns in Herdr panes]
  ORCH --> HERDR[herdr: progress display]
  TUI[tui: render and edit drafts, dashboard] --> ORCH
```

`orchestrate` owns the start plan, resume plan, draft rules, and blockers; `tui` renders and edits a draft it does not
compute. `runner` changes where a turn runs, never what runs; `herdr` is a display whose absence never changes a result.
Auto-close calls `closing`, so it follows the same recipe as `good-vibes done`.

Every prompt names an absolute request path, and `orchestrate` reads a valid request into a saved `Blocker` beside
`Pending`. A blocked hosted turn is classified: a Herdr dialog is held until a person answers or the wait deadline
passes, while a headless request stops at once. The lane recorder alone writes, so a view never parses stop text.

### Storage and read models

```mermaid
flowchart LR
  DS[docshape: flow headings and hint rule] --> CFG[config: layered settings]
  DS --> DOCS2[docs]
  DS --> CHANGE2[change]
  DS --> CHECK2[check]
  DS --> LENS[lens: repo guidance]
  DS --> CLI2[cli, orchestrate]
  DS --> INT2[interview: plain questions and answer fills]
  INT2 --> CLI2
  CFG --> CLI2
  CFG --> LENS
  LENS --> CLI2
  GITX[gitx: git and worktrees] --> CLI2
  FRONT[frontmatter and markdown] --> DOCS2
  FRONT --> CHANGE2
  FSX[fsx: repo-safe writes] --> TPL2[templates and init]
  VIEW[runview: one read-only answer] --> FEED[feed: status JSON]
  VIEW --> WATCH[watch: terminal frame]
  VIEW --> TUI2[dashboard]
  TICKET[ticket: external context] --> CLI2
```

`runview` assembles the one read model every view and the feed render, including the resolved blocker; an older run
keeps the stop-reason fallback. `docshape` names the flow's headings and one hint rule. `interview` holds the plain
questions the scaffold and the guided flow ask, and turns an answer into document text; `templates` renders its hints.

## Invariants

A change has one lifecycle, and each file has one owner. The binary alone writes and ticks `## TODO` and `## Reviews`
boxes, writes checkpoints, and commits; people write the proposal and the design's Key decisions, and people alone
accept; agents write the design's mechanics, handoffs, close-outs, and living docs. An agent fills Key decisions only
when it is empty, and says so. `good-vibes done` is gated on all `## TODO` and `## Reviews` boxes passing (and any
active run's final gate approving). The run worktree is the truth while a run is active.

```mermaid
stateDiagram-v2
  [*] --> proposed: propose scaffolds the why
  proposed --> accepted: a person records accepted_by
  accepted --> designed: proposal and design are filled in and the TODO passes the grammar
  designed --> implementing: a session or run starts
  implementing --> implementing: one task per turn
  implementing --> closed: auto-close in worktree or good-vibes done
  closed --> ADR: the only lasting record
  ADR --> [*]
```

```mermaid
flowchart TD
  BINARY[binary] -->|only writer| RECORDS[TODO and Reviews ticks, checkpoints, commits, run record]
  PERSON[person] -->|only writer| INTENT[proposal, Key decisions, acceptance fields]
  AGENT[agent] -->|only writer| PROSE[design mechanics, handoffs, close-outs, living docs]
  RUN[run worktree] -->|truth during a run| AGENT
  MAIN[main checkout] -->|truth after landing| PERSON
```

The design is the contract; a handoff carries state between phases. A guarded high-level doc changes only under an
accepted proposal that lists it in `amends`, once its first real fill is committed; a
[starter doc](GLOSSARY.md#starter-doc) is exempt until then. The final gate's docs pass judges the impact list; a code
reviewer does not judge docs unless a custom template renders `.ImpactDocs`. A stale doc verdict becomes a `[Docs]`
issue the final worker fixes.

## Cross-cutting concerns

### Config layering

```mermaid
flowchart LR
  DEFAULT[embedded defaults] --> USER[user config]
  USER --> PROJECT[project good-vibes.toml]
  PROJECT --> LOCAL[good-vibes.local.toml]
  LOCAL --> ENV[GOOD_VIBES_* env]
  ENV --> FLAG[command flags]
```

The highest layer wins; `config show --origin` names the source, and named tables such as `implement.pre_checks` merge
by key.

### Lenses

```mermaid
flowchart LR
  CFG[config: lenses with title, guidance, stages] --> LENS["lens: Load -> Set<br/>Sections, Unfilled, ReviewGuidance"]
  FILE[repo guidance file] --> LENS
  BASE[run base commit] --> STD["review: Load -> Stack<br/>Builtin, configured files, root REVIEW.md, Stable"]
  STD -->|"what standards do reviewers get?"| REVIEW
  LENS -->|"what sections does this stage add?"| SCAFFOLD[scaffold: a ## section with the guidance in a comment]
  LENS -->|"is each lens section filled?"| CHECK[check: status gate, then a finding per gap]
  LENS -->|"what guidance do reviewers get?"| REVIEW[reviewer, handoff-reviewer, final-reviewer:<br/>stable standards and root REVIEW.md, then a Lens block in Context;<br/>nested REVIEW.md in Rules on every turn; final-docs: the embedded doc rules]
```

The stable review standards are the built-in coding-standards document, or the files `implement.review_context` names,
plus the root `REVIEW.md` read at the run base, and a lens adds its guidance after them. A nested `REVIEW.md` covers the
changed paths under its folder and travels in `.Rules` on every reviewer turn, still read from the base. A lens feeds
the scaffold, `check`, and every code reviewer; the docs pass carries its own doc rules. No lenses leaves all three
unchanged.

### Harness adapters

```mermaid
flowchart LR
  REQ[harness request: prompt, model, role, step] --> ADAPTER{adapter}
  ADAPTER --> CLAUDE[Claude]
  ADAPTER --> OPENCODE[OpenCode]
  ADAPTER --> AGY[agy]
  ADAPTER --> GENERIC[generic]
  CLAUDE --> OUT[transcript, usage, verdict]
  OPENCODE --> OUT
  AGY --> OUT
  GENERIC --> OUT
```

One request shape; each adapter hides prompt, model, permission, session, and folder-access flags. Folder access is
derived from the request's directory, not carried in the request: when that directory is a linked worktree, the adapter
reads its git metadata and grants read-only reach into the main tree.

### Git and worktree safety

```mermaid
flowchart TD
  MAIN[main checkout] -->|run starts| WT[.good-vibes/worktrees/slug]
  LANE[group lane worktree] -->|land in design order| WT
  BASE[base branch tip] -->|sync before the final gate| WT
  WT -->|task commits| BRANCH[branch slug]
  BRANCH -->|commit --merge or --checkout| MAIN
  BRANCH -->|pr or landing Open PR| PR[remote and pull request]
  DIRTY[uncommitted changes] -.->|refuse or ask| MAIN
```

The binary stages and commits only what a run owns. A lane lands before the next grouped phase continues. Before the
final gate, the run base moves to the base branch's tip through a three-way tree merge and a checkpoint rebase, with one
integration round and a `sync` checkpoint when they conflict; the base branch itself moves only after the gate approves.

### Herdr integration

```mermaid
flowchart LR
  ORCH[orchestrate] -->|OSC 7501 progress| PANEL[good-vibes panel]
  ORCH -->|start, prompt, wait| AGENT[native agent panes in the run tab]
  ORCH -->|saved hold in status feed| PANEL
  ORCH -->|saved blocker in status feed| PANEL
  AGENT -->|live thoughts, edits, commands| PERSON[person]
  PANEL -->|status --json feed| PERSON
  PANEL -->|Open: terminal.show or terminal.peek| AGENT
  PANEL -->|Resume: exact feed command| ORCH
```

The panel only reads status and cannot mutate a run. A hold or a stop carries the saved blocker in the feed, and the
banner reads it before any live-agent fallback: it matches the agent by name and lane-qualified role, then offers
**Open** (a native pane with `terminal.show`, or `terminal.peek` for a sub-agent) and, once the run has stopped,
**Resume** (the exact feed command to an idle run shell or a new tab) as explicit person actions. A display or
navigation failure never changes the run; see [Herdr](docs/guides/herdr.md) for the split and failures.
