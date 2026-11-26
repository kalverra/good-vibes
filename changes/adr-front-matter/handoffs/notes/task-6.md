# Task 6

## Done

- Backfilled `closed` on every committed ADR with `good-vibes docs dates`, including the one file whose add exists only
  in a merge result. `docs dates --check` now reports `no missing dates`.
- Let `docs lint --fix` repair the five summaries that failed the summary rule, then rewrote by hand the ten summaries
  `summary-short` named plus the three fixed summaries that came back malformed.
- Regenerated `docs/llms.txt`, `docs/decisions/llms.txt`, and the nine `docs/decisions/areas/*.txt` maps. Each list is
  newest first with the date on the line.
- Added `--diff-merges=first-parent --no-patch` to `gitx.Repo.FirstAddedDate` so a path first carried by a merge commit
  still gets a date, with a regression test for that shape.
- Added the missing `area: review` to `changes/review-doc-suggestions/proposal.md`, which was the only thing keeping
  `good-vibes check` red. `docs lint --all` and `check` both pass.

## Deviations

`docs dates` skipped `docs/decisions/tui-master-detail.md` as "no git history". Its original proposal path was added in
a merge commit `8f6da94` that neither parent carried, and plain `git log --diff-filter=A` hides merge diffs, so the add
was invisible. The command now asks for first-parent merge diffs, which dates the file from that merge. The design's
description of the first-add lookup still holds.

Three summaries that `docs lint --fix` rewrote did not read as sentences: `concise-docs` ended at "comment vs.",
`herdr-app` led with "1. **Status.**", and `faster-agent-switches` was a good sentence the rule misread because it ended
in "30.". They are hand-written now, as are the ten `summary-short` ones.

## Open issues

`endsWithListMarker` treats any trailing number as a list marker, so a good summary ending in "20 to 30." fails the
summary rule and `--fix` replaces it. The rule and the design deliberately allow multi-digit markers, so a future change
should decide whether a trailing number is a marker or a value.

The backfilled dates are quoted (`closed: "2026-11-13"`) because they go through the same scalar encoder as a new ADR.
Hand-written dates without quotes still parse.

## Next-phase notes

Phase 3 is complete; the backfill leaves no `closed`, `summary`, or `summary-short` finding. `docs/decisions/areas/` is
new and untracked until the run commits it. Any later doc edit needs another `good-vibes docs index` before the final
gate.

## Commit

Backfill ADR dates and rewrite short summaries

Every committed ADR now carries the date its change closed, and each summary reads as a full sentence. Running the
backfill here found a merge-only add that `docs dates` could not see, so the first-added lookup now reads merge diffs.
