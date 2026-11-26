# Task 2 handoff

## Done

- Added optional proposal `summary` front matter. `check` errors on a bad sentence and warns under `docs.lint.summary_min`,
  and `done` writes the supplied sentence as the ADR summary ahead of the Decision section's first sentence.
- Fixed `FirstSentence` so a dot after digits or one letter is a list marker, not a sentence end, and made
  `summaryProblem` reject summaries that end in a colon or a list marker.
- Added the always-warning `summary-short` rule with `docs.lint.summary_min` (default 40, `0` off), plus config
  validation and the `docs.lint.summary_min` row in the generated config table.
- Added the summary comment to the proposal template, taught the `propose` and `close` skills about it, and refreshed
  `.agents/skills` with `good-vibes update`.
- Updated `reference/change-files.md`, `reference/commands.md`, `reference/config.md`, and
  `reference/doc-front-matter.md`.

## Deviations

None.

## Open issues

Existing ADRs now report `summary-short` warnings under the default floor in addition to the missing `closed` warnings
from task 1. Both are warnings, so `docs lint` still exits 0; the Phase 3 backfill rewrites the short ADR summaries.

## Next-phase notes

Phase 2 fixtures should carry both `closed` and a long-enough summary so the new lint rules do not add findings next to
the sort and lookup assertions. The end-to-end close fixture should set a proposal `summary` to exercise the ADR path.

## Commit

Add proposal summaries and a summary floor

A proposal can now name the ADR summary, so a change whose Decision section opens with a diagram or list still leads
with one clear sentence. Lint rejects summaries cut at a colon or list marker, and warns when a summary is too short to
say anything.
