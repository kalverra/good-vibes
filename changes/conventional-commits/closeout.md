# Close-out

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
- **Easier:** the pull request title carries the squash aggregate, so a squash-merged main branch keeps the type instead of only the proposal title.
- **Easier:** breaking changes are visible through `!` and a deduped `BREAKING CHANGE:` footer, even when a worker wrote the paragraph as body prose.
- **Easier:** obvious diffs are typed from changed paths without an extra LLM turn, and a wrong or missing type never fails a run.
- **Easier:** old untyped checkpoints replay unchanged when no path type applies, so no run record needed a new field.
- **Harder:** typing is advisory. A worker that writes a plain subject leaves that commit untyped, and one untyped constituent keeps a whole phase or squash aggregate untyped.
- **Harder:** path classification is all-or-nothing. One unclassified or mixed diff leaves the commit to its note, which is usually untyped.
- **Harder:** the breaking footer sits inside the provenance trailer block, where `git interpret-trailers --parse` cannot see any trailer because the token contains a space.
- **Revisit:** whether the all-or-nothing aggregate rule is too strict once real runs show how often workers type their notes.
- **Revisit:** whether a phase should be classified from its whole diff rather than from its tasks' path types.

## Alternatives considered

- **Keep free-form subjects.** Rejected because it is the status quo that produced 525 untyped commits.
- **Enforce the header with a commit-msg hook or commitlint.** Rejected because it turns a readability aid into a gate, validates human commits instead of the binary's, and hooks are local and skippable.
- **Require a type in every note and repair a missing one.** Rejected because it turns a note-quality problem into extra LLM turns or a blocked run.
- **Infer every type from keywords and never ask the worker.** Rejected because `feat` versus `refactor` is a judgment about intent, not a property of the diff.
- **Give close and final gate commits the aggregate task type.** Rejected because a close commit that only adds an ADR would be labeled `feat`, which is false and contradicts the path rule.
- **Type run commits but not the pull request title.** Rejected because under squash merges the title is the only subject that reaches the main branch.
- **Backfill the 525 untyped commits.** Rejected because it rewrites pushed history, and an LLM relabeling pass would still be guessing at intent.
- **Store the type on the checkpoint at write time.** Rejected because it adds a record field and leaves old runs untyped, while parsing the stored subject at replay types both.
- **Let the worker's type win over the path type.** Rejected because it trusts an opinion over a fact about the diff.
- **Aggregate the highest type even when some tasks are untyped.** Rejected because it can label a feature `docs`.
- **Lowercase the description.** Rejected because the spec does not require it and rewording the worker's text loses what it gains.

## Implementation notes

- **The close subject had two writers.** The design treated the close fallback in `closeCommitMessage` as the place to add `docs:`, but the real auto-close checkpoint subject is written earlier by `closing.Prepare`. The first cut only changed the fallback, so a close diff outside the class table stayed untyped. The final pass moved `docs: close <slug> into ADR` into the checkpoint writer and left the fallback as a safety net.
- **The plan implied two changed-path readers and two aggregates.** The final code has one `Repo.ChangedPaths`; `Worktree` delegates to it, and `squashAggregate` feeds both the squash subject and the pull request title. That is what keeps a replay and a lane, and the title and the subject, from disagreeing.
- **`Materialize` reaches the diff through a type assertion.** Its replayer parameter has no diff method, so it asserts a `ChangeReader`. A replayer without `ChangedPaths` replays untyped, which keeps the older fake replayers working but means path typing silently disappears from any custom replayer.
- **The worker rule is not checked.** `CheckTaskNote` and note repair accept any subject, so a run whose workers ignore the guidance stays untyped at every aggregate. That is deliberate for zero-failure runs, but it makes the typed share a behavior question, not a code guarantee.
- **Any `.md` is docs.** A resumed task that changed only its note under `changes/<slug>/` commits as `docs: ...`, because the note is Markdown. That is consistent with the class table but surprising when the task itself did no documentation work.
- **Phase aggregation reads task path types, not the phase diff.** A phase whose tasks are all docs stays docs even when the phase tree also moves code through a checkpoint the classifier could not type.
- **The breaking footer breaks trailer parsing.** `BREAKING CHANGE` is a valid footer token in the spec, but it contains a space, so `git interpret-trailers --parse` returns nothing for a block that includes it. `provenance.Parse` still finds `Change`, `ADR`, and the rest because it scans every line instead of trusting git's trailer parser.
- **A compact header stays prose.** The parser requires whitespace after the colon, so `feat:add` is treated as prose rather than a type. Type and scope are never truncated; only the description is cut to keep the subject at 72 runes.

## Follow-ups

- Measure the share of typed subjects in `git log` after a few real runs. If it stays low, propose a stronger worker rule or an advisory check; do not turn it into a gate.
- Decide whether the breaking footer belongs outside the provenance block, or whether a no-space token can carry it, so `git interpret-trailers --parse` can still read the trailer block on a breaking commit.
- Consider classifying a phase from its whole diff as well as its constituents, so a phase that moves code through unclassified checkpoints does not stay `docs`.
- Consider excluding `changes/<slug>/**` notes from docs classification, so a checkpoint that only edits its own note does not commit as `docs`.
- Consider wider test-helper conventions beyond `_test`, `.test.`, `.spec.`, and `testdata`/`test`/`tests` directories if path typing misses too many test-only diffs.
