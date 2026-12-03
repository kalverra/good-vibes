---
slug: conventional-commits
status: implementing
created: "2026-12-02"
summary: Give run commits and the pull request titles good-vibes writes a best-effort Conventional Commits header, so a reader of history, including a squash-merged main branch, sees what kind of change landed.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-02T15:56:27Z"
depends_on:
    - commit-provenance
area: runs
complexity: medium
risk: low
---

# Type the commits and pull requests good-vibes writes

## Context

A run commit has an imperative, capitalized subject capped at 72 characters, a short *why* body, and provenance
trailers. The formatter keeps a `type(scope):` prefix if a worker happens to write one, but never asks for one and never
adds one. The pull request title is the proposal H1.

The history shows the result. Of 668 commit subjects, 64 carry a Conventional Commits prefix, and all 64 date from
2026-11-05 or earlier. None of the 525 since carries one. Subjects such as `Move resume position into the run`,
`Close start-plan-inputs into ADR`, and `Shrink the start plan characterization test` say what changed but not whether
it was a feature, a fix, or a refactor.

Measured against [Conventional Commits 1.0.0][cc]:

- **No type.** The binary writes every run commit, yet emits none of the familiar `feat`, `fix`, `docs`, `refactor`,
  `perf`, `test`, `build`, `ci`, or `chore` vocabulary. Neither a reader nor a tool can filter by kind of change.
- **Any prefix passes as a type.** The current check accepts any lowercase word before a colon, so `wip:` or `misc:`
  looks valid.
- **Breaking changes are invisible.** Nothing emits `!` or the `BREAKING CHANGE:` footer. A worker that writes
  `BREAKING CHANGE:` in its note has the line folded into the body as prose.
- **Synthesized subjects are untyped and often noun phrases.** Phase commits use the phase name, squash commits the
  proposal title, close commits `Close <slug> into ADR`, final gate commits `Address final gate findings for <slug>`.
- **Squash merges keep only the pull request title.** When a team squash-merges, the pull request title becomes the one
  subject on the main branch. Typing every run commit does nothing there unless the title is typed too.

```mermaid
flowchart LR
  NOTE["Worker note<br/>subject + why"]:::today --> NORM["Normalize<br/>capitalize, 72 runes,<br/>keep any lowercase prefix"]:::today
  NORM --> GIT[Run commits<br/>no type]
  GIT --> PR["PR title<br/>proposal H1, no type"]:::today
  PR -->|squash| MAIN[Main branch subject<br/>no type]
  classDef today stroke-dasharray:4 4
```

The prior [commit messages ADR](../../docs/decisions/changes/commit-messages.md) left Conventional Commits out as a
non-goal. That ADR made run commits standard and *why*-focused. This change keeps that work and reverses only the
dialect choice. Typed subjects from 2026-11-04 and 2026-11-05 show the vocabulary was in use before the run pipeline
settled on untyped subjects.

[cc]: https://www.conventionalcommits.org/en/v1.0.0/

## Goals and non-goals

**Why now:** the binary already writes every run commit and pull request title, so it can add the type without a hook
anyone can skip. [commit-provenance](../../docs/decisions/docs/commit-provenance.md) makes the squash commit carry the
pull request title and body, so a typed title reaches the main branch in every merge style.

**Success looks like:**

- A run commit subject reads `type(scope): description` or `type: description` whenever the binary has a defensible
  type. The worker names the type when it writes its note. The binary classifies the obvious cases from the changed
  paths: only docs, only tests, only CI, or only dependency files. With no reliable signal, the subject stays untyped.
- Phase commits, squash commits, and pull request titles take the most significant type among their tasks.
- Close and final gate commits are typed from their own diff. A close commit only adds an ADR and removes a folder, so
  it is `docs`, not the aggregate type.
- A worker can mark a breaking change in its note, and the commit carries `!` and the `BREAKING CHANGE:` footer.
- An unknown prefix is treated as prose, not as a type.
- The why body and provenance trailers stay unchanged. No commit is rejected or reworded. A missing or unknown type
  costs no extra LLM turn and never blocks a run. Old untyped checkpoints still replay.

**Non-goals:**

- The link from commits to changes and ADRs. [commit-provenance](../../docs/decisions/docs/commit-provenance.md) covers
  it.
- Enforcing a type on commits humans write by hand, shipping a commit-msg hook, or failing a run for a bad subject.
- Driving version bumps or release notes from commit types. Release notes come from ADRs.
- Requiring a scope, or keeping a controlled scope vocabulary. Scope is optional and free-form; the binary does not
  invent one.
- Rewriting or backfilling pushed commits.
- Replacing the why body. The type says what kind of change it was; the body still says why.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1["Worker note<br/>subject + why"] --> B2[Parse]
    B2 --> B3["Prose subject"]
    B3 --> B4[Run commits<br/>no type]
    B4 --> B5["PR title<br/>proposal H1"]
  end
  subgraph After
    A1["Worker note<br/>type, scope, breaking flag,<br/>description + why"]:::new --> A2["Recognise type<br/>small vocabulary"]:::new
    A2 --> A3["Changed-path classifier<br/>docs, test, ci, build"]:::new
    A3 --> A4["Type chooser<br/>aggregate for phase, squash, PR;<br/>own diff for close, final"]:::new
    A4 --> A5["Typed header<br/>+ BREAKING CHANGE when set"]:::new
    A2 -.->|no reliable signal| A6[Untyped subject]
    A5 --> A7[Run commits]
    A5 --> A8["PR title<br/>typed"]:::new
  end
  classDef new stroke-width:3px
```

Make typing best-effort. The worker names the type, optional scope, and breaking flag in the `## Commit` section it
already writes, while the diff is in view. The binary recognises a small vocabulary (`feat`, `fix`, `docs`, `refactor`,
`perf`, `test`, `build`, `ci`, `chore`, `revert`), normalises case, and classifies from paths only when the diff proves
the type. It aggregates task types for phase, squash, and pull request titles, and types close and final gate commits
from their own diff. When no signal is reliable, it keeps today's untyped subject.

**Why this way.** The worker already writes the why with the diff in view, so the type costs no extra turn. Path
classification is a fact about the diff, not a model opinion, so it is safe to apply without asking. Typing the pull
request title is what makes the type survive a squash merge. Keeping a wrong or missing type out of the way preserves
today's zero-failure path: a bad note still produces a readable commit.

**Why `medium` (complexity).** The worker must hold the note contract, note parsing, the checkpoint record, the path
classifier, five commit shapes, and the pull request title in view at once. None of it touches concurrency, worktree
state, or security boundaries.

**Why `low` (risk).** A wrong type is cosmetic and the fallback is today's subject, so no run fails and no link breaks.
The formatter and type chooser are pure functions that unit tests can cover for every shape and fallback. Only the
worker-to-binary note contract is partly covered by fixtures.

No high-level doc needs an amendment: the change sharpens what the commit formatter and pull request title write without
moving a module's responsibility.

## Alternatives considered

- **Keep free-form subjects.** Rejected. It is the status quo that produced 525 untyped commits.
- **Enforce the header with a commit-msg hook or commitlint.** Rejected. It turns a readability aid into a gate,
  validates human commits instead of generating the binary's, and hooks are local and skippable.
- **Require a type in every note and repair when it is missing.** Rejected. It turns a note-quality problem into extra
  LLM turns or a blocked run.
- **Infer every type from keywords and never ask the worker.** Rejected. `feat` versus `refactor` is a judgment about
  intent, not a property of the diff.
- **Give close and final gate commits the aggregate task type.** Rejected. A close commit that only adds an ADR would be
  labeled `feat`, which is false and contradicts the path rule.
- **Type run commits but not the pull request title.** Rejected. Under squash merges, the title is the only subject that
  reaches the main branch.
- **Backfill the 525 untyped commits.** Rejected. It rewrites pushed history, and an LLM relabeling pass would still be
  guessing at intent.
