# Task 1 handoff

## Done

- Replaced `lastUsedPair` with `usedPairs`, which reads each of the newest 50 runs and derives its lineup from the saved
  pair, the roster, `Final`, or `Roles`; mixed or workerless runs are skipped.
- Grouped equal lineups by worker and reviewers, ranked them by count, then matching saved rating, then newest run, and
  offered up to three as `history`-sourced records ahead of suggestions. Each carries a `ran in N of the last 50 runs`
  reason.
- Guarded history behind a non-nil brief, the same rule suggestions follow, so pinned lineups add nothing.
- Changed `PairSourceLabel` from `last used` to `used`, and updated the GLOSSARY **Pair** and **Start plan** entries.
- Added tests for the old run shapes, use counts and one-offs, rating and newest ties, the window, the three-lineup limit,
  grouping with the newest name, and the nil brief.
- Added the missing `closed` date to `docs/decisions/adr-front-matter.md`, which the markdown rewrap made a changed doc
  and docs lint raised from a warning to an error.

## Deviations

None.

## Open issues

- `PairInput.Installed` still checks only harness names, so a used lineup whose exact model disappeared is offered until
  phase 2 replaces it with `PairHarness` checks.
- The reason line always says `of the last 50 runs`, even when the store holds fewer than 50 runs.

## Next-phase notes

- Suggest trimming to `suggestTail` (2) after any used lineup belongs to the next task; suggestions are currently all
  added after the used lineups.
- Grouping uses the roles as saved. Phase 2 adds `PairInput.Resolve` so tier and exact-model spellings of one model share
  a count.
- Docs in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` still say `last used`; the docs task owns
  them.

## Commit

Offer the lineups past runs used

The start screen read one saved pair and usually found nothing, so it opened on an untried suggestion. Counting every
run's lineup and ranking by use makes the opening choice match the lineup a person actually runs.
