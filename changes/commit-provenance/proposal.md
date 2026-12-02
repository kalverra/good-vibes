---
slug: commit-provenance
status: implementing
created: "2026-12-02"
summary: Make the change and ADR trailers good-vibes already writes survive squash merges and renames, and add a lookup that goes from any line of code to the change, ADR, and plan behind it.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-02T15:56:27Z"
area: docs
complexity: medium
risk: medium
---

# Lead readers from code to the change behind it

## Context

A person or agent reading code often needs to know why it is shaped the way it is. good-vibes has the answer: every
change leaves an ADR, and while the change is active its proposal, design, and handoffs hold the full plan. Git history
should be the path from a line of code to that record. Today the path is broken.

**The link is write-only.** Every run commit ends with `Change`, `ADR`, `Phase`, and `Ticket` trailers. Nothing reads
them.

- `docs for --git`, the one history lookup, finds ADRs by an ADR file added in the same commit, or by a known slug in
  the subject. It misses `--per task` and `--per phase` runs, where task commits touch code and a separate close commit
  adds the ADR.
- The lookup answers "which ADRs ever touched this path". On a busy file that is a long list. The question a reader
  actually has is about one line.
- `ADR: <path>` is a path. A renamed or moved ADR breaks every trailer that names it, and those trailers stay in history
  forever.
- `done` deletes the change folder. A `Phase: 4 (name)` trailer points into a design that no longer exists, and no
  trailer names the task at all.

**Squash merges throw most of it away.** Many teams merge pull requests on GitHub as one squashed commit. Then:

- `git blame` on the main branch lands on the squash commit. The task commits, their why bodies, and their `Phase`
  trailers are no longer on that branch.
- GitHub's default squash message is a list of every commit message in the branch, sometimes followed by
  `Co-authored-by:` lines. Git reads only the last trailer block, so `Change` and `ADR` are buried in the middle and a
  trailer parser misses them.
- If the change folder is added and deleted inside one pull request, the squash diff never contains it. The proposal,
  design, and handoffs never reach the main branch. They survive only behind GitHub's pull request refs, which the
  `pr-body` permalinks already point to.

One thing works by accident: the close commit is squashed together with the code, so the same-commit ADR check links
them.

```mermaid
flowchart LR
  COMMITS["Run commits<br/>Change, ADR, Phase trailers"]:::today --> PR["Pull request<br/>body = pr-body"]
  PR -->|squash, default message| MAIN["Main branch commit<br/>concatenated messages<br/>trailers buried"]:::lost
  COMMITS -->|merge or rebase| MAIN2[Main branch commits<br/>trailers intact]
  MAIN --> LOOKUP["docs for --git<br/>per path, same-commit ADR"]:::today
  MAIN2 --> LOOKUP
  LOOKUP --> MISS["No per-line answer<br/>no plan, no task"]:::lost
  classDef today stroke-dasharray:4 4
  classDef lost stroke:#c00
```

## Goals and non-goals

**Why now:** the binary already writes every run commit and every pull request body. It can make the link it already
writes survive and be read, without asking anyone to remember a hook or rewrite anything. Every run until then repeats
the gaps above.

**Success looks like:**

- **From a line to its intent.** Given a file and line, one command answers: which change wrote it, the commit's why,
  the ADR's summary and path, and, when it can be found, the task text and a link to the design. This works for
  `--per task`, `--per phase`, and `--per squash` runs, and for pull requests merged by merge, rebase, or squash.
- **The path lookup links every grouping.** `docs for --git` reads the same trailers, so per-task and per-phase runs
  resolve to their ADR the way squash runs already do.
- **Links survive renames and squashes.** The lookups resolve a change by its slug and ADR id, using the path only as a
  hint. They find `Change` and `ADR` lines anywhere in a commit body, not only in the final trailer block. They read a
  pull request number from a squash subject.
- **The squash commit is a good commit.** A pull request body good-vibes publishes ends in a trailer block. With the
  repo set to build squash commits from the pull request title and body, the squash commit on the main branch carries
  the intent, links to the proposal, design, and ADR, and readable trailers. `good-vibes check` reports when a GitHub
  repo's squash settings would bury them.
- **The plan is reachable after it is deleted.** Each task commit names its task. With the network, the lookup can
  follow a squash commit to its pull request's commits and blame inside them to find the task that wrote a line. Without
  the network, it falls back to the change and ADR.
- **The ADR holds what lasts.** Intent a future reader needs, such as key tradeoffs and why the code is shaped this way,
  goes in the ADR's implementation notes. In a squash repo, the design and handoffs are working notes that live only
  behind pull request refs.
- **Nothing gets harder.** The why body and existing trailers stay. Old commits without a `Task` trailer still resolve
  to their change and ADR. The lookup works offline for everything except the optional per-task step for squash merges.

**Non-goals:**

- Commit types and the subject format. [conventional-commits](../conventional-commits/proposal.md) covers them and
  builds on this change.
- Changing a repo's merge settings. good-vibes reports a squash setting that buries trailers and says how to fix it. A
  person decides.
- Requiring squash, merge, or rebase. The docs say that merge and rebase keep the full per-task history, and that under
  squash the pull request is the record.
- Linking commits humans write by hand. They resolve only if they carry the trailers.
- Storing commit hashes or pull request numbers in ADRs, or keeping a reverse index. Replay and signing would churn the
  ADR, and history already answers the question.
- Forges other than GitHub for the squash setting check and the pull request fetch. The trailer and body scans work on
  any history.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1["Run commits<br/>Change, ADR, Phase"] --> B2["PR body<br/>pr-body"]
    B2 --> B3["Squash commit<br/>trailers buried"]
    B3 --> B4["docs for --git<br/>per path,<br/>same-commit ADR"]
  end
  subgraph After
    A1["Run commits<br/>+ Task trailer"]:::new --> A2["PR body<br/>pr-body + trailer block"]:::new
    A2 --> A3["Squash commit<br/>from PR title and body"]:::new
    CHK["check: squash<br/>setting warning"]:::new -.-> A3
    A1 -->|merge or rebase| A4
    A3 --> A4["Lookup<br/>blame a line, scan body<br/>for Change and ADR,<br/>resolve by slug or id"]:::new
    A4 -.->|optional, network| A5["PR commits<br/>blame again,<br/>task + design link"]:::new
    A4 --> A6["docs for --git<br/>reads trailers too"]:::new
  end
  classDef new stroke-width:3px
```

Treat history as the path from code to its record, and make both ends of the path work. On the writing side, the binary
names the task in each task commit and ends each pull request body with the trailers, so the squash commit it wants on
the main branch is one repo setting away. On the reading side, a new blame-based lookup goes from a line to its commit,
reads the change and ADR from anywhere in the body, resolves them by slug or id, and, when the line came from a squash,
can follow the pull request back to its task commits. The existing per-path lookup reads the same trailers.

**Why this way.** Under squash, the pull request title and body are the only message that reaches the main branch, so
writing the body well, plus one repo setting, is the cheapest way to keep the link. Reading the trailers from anywhere
in a body, and resolving by slug or id, makes old commits, renamed ADRs, and GitHub's default squash format work without
new stored state. Blame answers the reader's real question, about one line, where a per-path list does not. The pull
request fetch is optional because it needs the network. The offline answer, the change and its ADR, is already enough to
find the intent.

**Why `medium` (complexity).** The worker must hold the commit trailers, the pull request body, two lookups, and the
GitHub repo settings in view at once, and parse messages it did not write. None of it touches concurrency, worktree
state, or security boundaries.

**Why `medium` (risk).** The lookup feeds `docs for`, which agents run before editing code, so a wrong link misleads
every reader. Lookup tests can cover each grouping, merge style, and fallback against fixture histories. But the GitHub
squash setting and the pull request ref fetch are external, and only partly exercised by tests.

No high-level doc needs an amendment: the change adds a lookup and a trailer block without moving a module's
responsibility. The design adds glossary terms if it coins any.

## Alternatives considered

- **Keep the trailers write-only.** Rejected. Per-task and per-phase runs stay unlinked, and under squash merges no
  readable link survives.
- **Require rebase or merge instead of squash.** Rejected as a requirement. Teams choose their merge style. The docs
  recommend merge or rebase for the full history, and the pull request carries the record when they squash.
- **Rebuild the plan from the commit that deleted the change folder.** Rejected as the main path. Under squash, that
  commit never reaches the main branch. Pull request refs and `pr-body` permalinks survive on GitHub, and the ADR holds
  what must last offline.
- **Write commit hashes or pull request numbers into the ADR.** Rejected. Replay and signing churn the ADR, and the PR
  number is often unknown at close. History and squash subjects already carry the link.
- **Parse only the final trailer block, as git does.** Rejected. GitHub's default squash message buries the trailers,
  and many repos will keep the default.
