---
id: adr-commit-provenance
title: Lead readers from code to the change behind it
type: decision
summary: Make the change and ADR trailers good-vibes already writes survive squash merges and renames, and add a lookup that goes from any line of code to the change, ADR, and plan behind it.
area: docs
touched:
    - GLOSSARY.md
    - internal/change
    - internal/cli
    - internal/docs
    - internal/gitx
    - internal/orchestrate
    - internal/provenance
    - internal/publish
related:
    - change-lifecycle
    - commands
    - doc-front-matter
    - glossary
    - living-docs
    - orchestrated-runs
    - run-state
closed: "2026-12-02"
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

- Commit types and the subject format. [conventional-commits](../../../changes/conventional-commits/proposal.md) covers
  them and builds on this change.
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

## Alternatives considered (proposal)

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

## Overview

`internal/provenance` now owns the trailer grammar for both writers and readers. Every run commit names its tasks, a
published pull request body ends in the change-level block, and two lookups read that block back: `docs for --git` per
path, and the new `docs why` per line, with an optional fetch that follows a squash commit to its task.

```mermaid
flowchart LR
  subgraph Write
    ORCH["orchestrate<br/>Task trailer"] --> COMMIT["run commits<br/>Change, ADR, Phase, Task, Ticket"]
    PB["pr-body"] --> BODY["PR body<br/>change-level trailer block"]
  end
  subgraph Read
    LINE["code line"] --> WHY["docs why"]
    WHY --> BLAME["git blame HEAD"]
    BLAME --> PARSE["provenance.Parse<br/>any line in the body"]
    PARSE --> ADR["ADR by file stem,<br/>then adr-slug id"]
    PARSE -. "squash + --fetch" .-> PR["refs/pull/N/head<br/>blame near the line"] --> TASK["task commit<br/>Task and design"]
    PATH["code path"] --> FOR["docs for --git"]
    FOR --> PARSE
  end
  COMMIT -.-> BLAME
  BODY -. "PR_BODY squash" .-> BLAME
  PUB["publish<br/>squash settings warning"] -.-> BODY
```

## Consequences

- Easier: a reader gets the change, the commit's why, the task, and the ADR behind one line, without knowing the history
  layout.
- Easier: `docs for --git` now links `--per task` and `--per phase` runs, because it reads commit bodies instead of
  relying on an ADR added in the same commit.
- Easier: a moved or renamed ADR still resolves, because a slug is looked up by ADR file stem and then by `adr-<slug>`
  id, with the path only a hint.
- Easier: the trailer vocabulary has one owner, so the orchestrate writer, `pr-body`, `gitx`, and `docs why` cannot
  drift apart.
- Easier: a squash merge on a repo set to `PR_TITLE`/`PR_BODY` keeps a readable record, and `publish` warns with the
  command that fixes the settings when it would not.
- Harder: squash repos depend on two repository settings, and a reader cannot rely on the task history surviving.
- Harder: `docs why --fetch` needs the network, matches by exact line text within 50 lines, and gives up rather than
  guess when the line moved or repeats.
- Harder: `docs for --git` reads up to 200 commit bodies instead of subjects, so a deep history costs more.
- Revisit: a large squash lists every task, so the trailer block grows with the run.
- Revisit: the squash-settings warning reaches `pr` and `pr --current` but not the landing flow, and a dry run never
  reads the settings.

## Alternatives considered

- **Keep the trailers write-only.** Rejected. Per-task and per-phase runs stay unlinked, and a squash merge leaves no
  readable link at all.
- **Require merge or rebase.** Rejected as a requirement. Teams choose their merge style; the docs recommend merge or
  rebase for the full history, and the pull request carries the record under squash.
- **Rebuild the plan from the commit that deleted the change folder.** Rejected as the main path. Under squash that
  commit never reaches the main branch, so only pull request refs and the ADR remain.
- **Store commit hashes or pull request numbers in the ADR.** Rejected. Replay and signing would churn the ADR, and the
  number is often unknown at close.
- **Parse only the final trailer block, as git does.** Rejected. GitHub's default squash message buries the trailers in
  concatenated commit messages, and many repos keep that default.
- **Use `gh` to map a squash commit to its pull request.** Rejected in favor of `git fetch refs/pull/N/head`, which
  works against any fetchable GitHub remote and needs no extra tool call.
- **Keep task text only in phase-commit bullets.** Rejected. Bullets are prose that changes with wording, and a task
  commit has none; a keyed trailer parses everywhere.
- **List every task in the pull request body.** Rejected. Reviewers read that body first, and the task is recoverable
  with `--fetch`; the body keeps change-level keys only.
- **Warn from `good-vibes check`.** Rejected. `check` runs as an offline commit hook and in CI and must not call `gh`;
  `publish` already talks to GitHub, so the warning lives there.

## Implementation notes

The plan moved in two places. The proposal put the squash-settings warning in `check`; the design moved it to `publish`
because `check` must stay offline. The design asked for a blame over `merge-base..FETCH_HEAD`; git blame accepts one
revision, so the code blames `FETCH_HEAD` and rejects a hit at the merge base or an ancestor of it, which gives the same
range. The final review also pulled `docs why` and `gitx` onto `provenance.Parse` and `IsTrailerLine`, removing their
own copies of the grammar.

Limits a user will hit:

- `docs why` blames `HEAD` only, so the line must be committed, and a squash commit answers with the change and ADR
  until `--fetch` reaches the task.
- `--fetch` writes the shared `FETCH_HEAD`, so two runs in one repository can race; a successful fetch prints nothing
  extra in text, and `--json` carries the `fetch` details.
- The `pr` hint appears only when the subject ends in `(#N)`; `--remote` is ignored without `--fetch`.
- A commit with only `Task` or `Phase` trailers still falls back to the path's `docs for` matches, because the fallback
  keys on `Change` or `ADR`.
- The PR body's `ADR` trailer names the record path even for an active change, so a squash before close can point at a
  file that does not exist yet.
- `docs for --git` returns every slug it parses; the docs layer drops the ones that resolve to no ADR, so any other
  caller must filter too.
- Only GitHub answers `SquashSettings`; another provider must return `ok = false` to stay silent.

## Follow-ups

- Surface `Result.Warnings` in the landing flow, which calls `publishSingleRun` without printing them, so a squash
  setting that buries the record is reported wherever a pull request is published.
- Cap the number of `Task` trailers a squash commit carries, or summarize past a threshold, so a large run does not bury
  the change-level record.
- Skip or mark the `ADR` trailer in a PR body when the record path does not exist yet, so a squash before close never
  names a missing file.
- Add a revision or range argument to `docs why`, so an agent can ask about a line at a ref other than `HEAD` without
  checking the ref out.
- Fetch pull request heads into a per-run `FETCH_HEAD` substitute, or serialize the fetch, so concurrent
  `docs why --fetch` runs cannot race.
- Measure `docs for --git` on this repository's full history and lower the 200-commit scan if reading bodies pushes the
  command past a comfortable time.
- Reject `--remote` without `--fetch` instead of ignoring it, so a typo in a flag name does not pass silently.

## Docs checked

- docs/concepts/living-docs.md — still true: it says `docs for` matches ADRs via `touched`, `related`, or git history,
  which still holds; trailer and id details live in the commands reference. (claude@claude-opus-5-5)
- docs/reference/doc-front-matter.md — still true: the diff reads the existing `id` field for `adr-<slug>` resolution
  and adds no front matter field or lint rule. (claude@claude-opus-5-5)
- docs/reference/run-state.md — still true: the commit formatter reads `Checkpoint.Task` and `Checkpoint.Message` it
  already saved; the run record, blocker fields, and read model are unchanged. (claude@claude-opus-5-5)
