# Task 7

## Done

- `GateState` gained `Impact`, the sorted union of every final review round's impact docs, and `Checked`, the per-doc
  outcome set at approval. `GateVerdict` now persists each reviewer's `Docs` verdicts.
- `approveFinalGate` reads the final diff once, marks an impact doc `updated` when the diff edits it, and otherwise
  keeps the reviewing round's still-true reasons as `reason (reviewer)`. A doc with neither is `not judged`.
- `BuildSummary` renders `## Docs checked` after `## Final gate` when `Checked` is non-empty:
  `path — updated`, `path — still true: reason (reviewer)`, or `path — not judged`.
- `Store.Done` reads `## Docs checked` from `summary.md` and appends that body as the ADR's last section. A change with
  no summary, or a summary without the section, produces the same ADR as before.
- `docs/concepts/orchestrated-runs.md` lists the new Run summary bullet and says `done` carries the section into the
  ADR; `docs/concepts/change-lifecycle.md` describes the carry in the close step and the Decisions section.

## Deviations

None.

## Open issues

- A custom final reviewer template that never renders `.ImpactDocs` still has an empty `GateState.Impact` unless a
  default-template round ran in the same gate, so its summary has no `## Docs checked` section at all rather than
  `not judged` lines. The design's "not judged" case is reached through the default template's re-ask path.
- The ADR section is prose carried from the summary. `doc-principles` line budgets for ADRs would count it against the
  decision doc's budget.

## Next-phase notes

- Task 8 owns the `close` skill wording in both copies and the golden files; the binary behavior it describes is in
  place now.
- Phase 6 adds `covers` to this repo's docs. Any doc added there will appear in later runs' impact lists and summary
  sections with no further code change.
- `## Docs checked` is rendered from `GateState.Checked` alone, so an old `state.json` without the field keeps
  rendering a summary with no section.
