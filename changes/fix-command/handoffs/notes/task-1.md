# Task 1: Add `internal/fix` and `good-vibes fix`

## Done

- Added `internal/fix` with the five ordered steps: ADR folders, ADR summaries, ADR dates, generated regions, and the
  docs index. `Run` is idempotent, reports `Wrote`/`Note` per step, and returns the first step error after finishing the
  later steps.
- Added `good-vibes fix [--fast]` to the `flow` group. It prints `wrote <path>` per changed path, `ok` when nothing
  changed, and step notes on stderr.
- Centralized the "project keeps an index" rule in `docs.Tree.KeepsIndex` and used it in `closing`, `StaleIndexes`,
  `docs area`, and `fix`. `WriteIndex` now writes only bytes that differ, including the nav file and orphan removals.
- Added fixture coverage for all five kinds of drift, a second run that writes nothing, ADR move parity with
  `PlanMoves`, a surviving `closed` date, no move without declared areas, `--fast`, and no index creation. Added CLI and
  `WriteIndex` idempotence tests.
- Docs: generated `fix` command row, commands reference paragraph and `covers`, architecture `fix` node and read-only
  `check` line, and the `Derived file` and `Fix` glossary terms.

## Deviations

- The proposal amended only `architecture`, but the task requires glossary terms. Added `glossary` to `amends` so the
  high-level guard accepts the new entries.
- Raised the `commands.md` `max_lines` budget from 760 to 775 and architecture `max_prose_lines` from 24 to 25 to fit
  the required docs without deleting existing prose.
- Fixed an unrelated pre-existing `unparam` lint failure in `internal/cli/prbody_internal_test.go`; the full lint check
  failed on it. Also kept one lint auto-fix in `internal/orchestrate/review_test.go`.
- The markdown gate reflowed `docs/concepts/orchestrated-runs.md` and two unrelated ADRs, and reported a duplicate
  `## Alternatives considered` heading in `docs/decisions/release/pr-body-links-first.md`. Renamed the second heading to
  `## Alternatives considered later` so the rule passes without deleting the record.

## Open issues

None.

## Next-phase notes

- The Markdown and configured-fixer steps, plus `Options.Changed` and `Options.NoChecks`, remain for the next task. They
  belong between `adr-dates` and `generated` in `Run`.
- The CLI already surfaces `Step.Note` on stderr as `note: <step>: <note>`.
- Because `WriteIndex` now returns only changed paths, callers that print `wrote` lines are quiet on repeat runs.

## Commit

Add a fix command for mechanical docs drift

The docs writers each live behind their own subcommand, so agents rewrite mechanical drift by hand. The new command runs
the ADR folder, summary, date, generated region, and index steps in one idempotent pass and reports what it wrote.
