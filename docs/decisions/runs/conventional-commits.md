---
id: adr-conventional-commits
title: Type the commits and pull requests good-vibes writes
type: decision
summary: Give run commits and the pull request titles good-vibes writes a best-effort Conventional Commits header, so a reader of history, including a squash-merged main branch, sees what kind of change landed.
area: runs
touched:
    - internal/change
    - internal/cli
    - internal/closing
    - internal/gitx
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/ship
related:
    - change-lifecycle
    - commands
    - orchestrated-runs
    - run-state
closed: "2026-12-03"
builds_on:
    - adr-commit-provenance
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

The prior [commit messages ADR](../changes/commit-messages.md) left Conventional Commits out as a non-goal. That ADR
made run commits standard and *why*-focused. This change keeps that work and reverses only the dialect choice. Typed
subjects from 2026-11-04 and 2026-11-05 show the vocabulary was in use before the run pipeline settled on untyped
subjects.

[cc]: https://www.conventionalcommits.org/en/v1.0.0/

## Goals and non-goals

**Why now:** the binary already writes every run commit and pull request title, so it can add the type without a hook
anyone can skip. [commit-provenance](../docs/commit-provenance.md) makes the squash commit carry the pull request title
and body, so a typed title reaches the main branch in every merge style.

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

- The link from commits to changes and ADRs. [commit-provenance](../docs/commit-provenance.md) covers it.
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

## Alternatives considered (proposal)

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

## Overview

```mermaid
flowchart LR
  subgraph inputs[Inputs]
    NOTE["Worker note<br/>typed subject, why,<br/>BREAKING CHANGE paragraph"]
    DIFF["Changed paths"]
  end
  NOTE --> PARSE["ParseHeader<br/>ten-type vocabulary;<br/>unknown prefix stays prose"]
  DIFF --> CLASS["ClassifyPaths<br/>docs, test, ci, build"]
  PARSE --> CHOOSE["Choose type<br/>path wins, note fallback,<br/>revert always wins"]
  CLASS --> CHOOSE
  CHOOSE --> FMT["Format commit<br/>type(scope)!: description<br/>+ deduped breaking footer"]
  FMT --> DIRECT["Task, close, final commits<br/>typed from their own diff"]
  CHOOSE --> AGG["Aggregate phase and squash<br/>most significant type,<br/>shared scope, any breaking"]
  AGG --> AGGCOMMIT["Phase and squash commits"]
  AGG --> TITLE["Typed pull request title"]
  CHOOSE -.->|no reliable signal| UNTYPED["Untyped subject<br/>same as before"]
```

## Consequences

- **Easier:** history carries a Conventional Commits header, so a reader or tool can filter commits by kind of change.
- **Easier:** the pull request title carries the squash aggregate, so a squash-merged main branch keeps the type instead
  of only the proposal title.
- **Easier:** breaking changes are visible through `!` and a deduped `BREAKING CHANGE:` footer, even when a worker wrote
  the paragraph as body prose.
- **Easier:** obvious diffs are typed from changed paths without an extra LLM turn, and a wrong or missing type never
  fails a run.
- **Easier:** old untyped checkpoints replay unchanged when no path type applies, so no run record needed a new field.
- **Harder:** typing is advisory. A worker that writes a plain subject leaves that commit untyped, and one untyped
  constituent keeps a whole phase or squash aggregate untyped.
- **Harder:** path classification is all-or-nothing. One unclassified or mixed diff leaves the commit to its note, which
  is usually untyped.
- **Harder:** the breaking footer sits inside the provenance trailer block, where `git interpret-trailers --parse`
  cannot see any trailer because the token contains a space.
- **Revisit:** whether the all-or-nothing aggregate rule is too strict once real runs show how often workers type their
  notes.
- **Revisit:** whether a phase should be classified from its whole diff rather than from its tasks' path types.

## Alternatives considered

- **Keep free-form subjects.** Rejected because it is the status quo that produced 525 untyped commits.
- **Enforce the header with a commit-msg hook or commitlint.** Rejected because it turns a readability aid into a gate,
  validates human commits instead of the binary's, and hooks are local and skippable.
- **Require a type in every note and repair a missing one.** Rejected because it turns a note-quality problem into extra
  LLM turns or a blocked run.
- **Infer every type from keywords and never ask the worker.** Rejected because `feat` versus `refactor` is a judgment
  about intent, not a property of the diff.
- **Give close and final gate commits the aggregate task type.** Rejected because a close commit that only adds an ADR
  would be labeled `feat`, which is false and contradicts the path rule.
- **Type run commits but not the pull request title.** Rejected because under squash merges the title is the only
  subject that reaches the main branch.
- **Backfill the 525 untyped commits.** Rejected because it rewrites pushed history, and an LLM relabeling pass would
  still be guessing at intent.
- **Store the type on the checkpoint at write time.** Rejected because it adds a record field and leaves old runs
  untyped, while parsing the stored subject at replay types both.
- **Let the worker's type win over the path type.** Rejected because it trusts an opinion over a fact about the diff.
- **Aggregate the highest type even when some tasks are untyped.** Rejected because it can label a feature `docs`.
- **Lowercase the description.** Rejected because the spec does not require it and rewording the worker's text loses
  what it gains.

## Implementation notes

- **The close subject had two writers.** The design treated the close fallback in `closeCommitMessage` as the place to
  add `docs:`, but the real auto-close checkpoint subject is written earlier by `closing.Prepare`. The first cut only
  changed the fallback, so a close diff outside the class table stayed untyped. The final pass moved
  `docs: close <slug> into ADR` into the checkpoint writer and left the fallback as a safety net.
- **The plan implied two changed-path readers and two aggregates.** The final code has one `Repo.ChangedPaths`;
  `Worktree` delegates to it, and `squashAggregate` feeds both the squash subject and the pull request title. That is
  what keeps a replay and a lane, and the title and the subject, from disagreeing.
- **`Materialize` reaches the diff through a type assertion.** Its replayer parameter has no diff method, so it asserts
  a `ChangeReader`. A replayer without `ChangedPaths` replays untyped, which keeps the older fake replayers working but
  means path typing silently disappears from any custom replayer.
- **The worker rule is not checked.** `CheckTaskNote` and note repair accept any subject, so a run whose workers ignore
  the guidance stays untyped at every aggregate. That is deliberate for zero-failure runs, but it makes the typed share
  a behavior question, not a code guarantee.
- **Any `.md` is docs.** A resumed task that changed only its note under `changes/<slug>/` commits as `docs: ...`,
  because the note is Markdown. That is consistent with the class table but surprising when the task itself did no
  documentation work.
- **Phase aggregation reads task path types, not the phase diff.** A phase whose tasks are all docs stays docs even when
  the phase tree also moves code through a checkpoint the classifier could not type.
- **The breaking footer breaks trailer parsing.** `BREAKING CHANGE` is a valid footer token in the spec, but it contains
  a space, so `git interpret-trailers --parse` returns nothing for a block that includes it. `provenance.Parse` still
  finds `Change`, `ADR`, and the rest because it scans every line instead of trusting git's trailer parser.
- **A compact header stays prose.** The parser requires whitespace after the colon, so `feat:add` is treated as prose
  rather than a type. Type and scope are never truncated; only the description is cut to keep the subject at 72 runes.

## Follow-ups

- Measure the share of typed subjects in `git log` after a few real runs. If it stays low, propose a stronger worker
  rule or an advisory check; do not turn it into a gate.
- Decide whether the breaking footer belongs outside the provenance block, or whether a no-space token can carry it, so
  `git interpret-trailers --parse` can still read the trailer block on a breaking commit.
- Consider classifying a phase from its whole diff as well as its constituents, so a phase that moves code through
  unclassified checkpoints does not stay `docs`.
- Consider excluding `changes/<slug>/**` notes from docs classification, so a checkpoint that only edits its own note
  does not commit as `docs`.
- Consider wider test-helper conventions beyond `_test`, `.test.`, `.spec.`, and `testdata`/`test`/`tests` directories
  if path typing misses too many test-only diffs.

## Docs checked

- docs/concepts/change-lifecycle.md — still true: its pull request text says the title comes from the same record as
  `pr-body`. It does not state the title text, and `docs/reference/commands.md` owns the typed-title rule.
  (claude@claude-sonnet-5-5)
- docs/reference/run-state.md — still true: the change adds no run record, cursor, or checkpoint fields. Subjects are
  shaped at replay from the stored `CommitSubject` and `CommitBody`. (claude@claude-sonnet-5-5)
