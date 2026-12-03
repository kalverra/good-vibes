## Done

- Aggregated each phase commit's type from every constituent's effective header, taking the most significant type,
  keeping a scope only when all constituents share it, and marking breaking when any does.
- Aggregated the squash commit from its tasks and final gate while leaving out the close checkpoint, which is always
  docs.
- Changed the close fallback subject to `docs: close <slug> into ADR`.
- Documented path-first typing, phase and squash aggregation, and the new close default in the commit section of
  `docs/concepts/orchestrated-runs.md`.

## Deviations

- Aggregation also treats a constituent's `BREAKING CHANGE:` footer as breaking even when its subject has no `!`. The
  design says breaking follows the constituent flags, but the footer is the fact that sets `!` on that constituent's own
  commit, so the aggregate sees it too.
- `squashPlans` now receives the path types alongside the phase planner, so the squash aggregate sees path-typed tasks
  and final gate fixes as the design's single `CommitPlans(run, per, changed)` signature implies.

## Open issues

- Phase aggregation uses each task's own path type, not the phase commit's whole diff. A phase whose tasks are all docs
  stays docs even when the phase tree also moves code through a checkpoint the classifier could not type; that is what
  aggregating constituents means, but it is not the same as classifying the phase diff.

## Next-phase notes

- Phase 3's `RunHeader(run, changed)` can call `classifyCheckpoints(run, changed)`, then `effectiveHeaders` and
  `aggregateHeader` over the same close-excluded list. Both helpers are unexported in `commit.go`.
- `aggregateHeader` takes a breaking flag separately from the headers, so callers pass whether `liftBreakingChanges`
  found any footer.

## Commit

Aggregate commit types across phases and squashes

Phase and squash subjects now carry the type their tasks and final gate share, so
a run's history reads as Conventional Commits instead of only its task commits.
The close default is typed too, keeping the decision-record commit legible.
