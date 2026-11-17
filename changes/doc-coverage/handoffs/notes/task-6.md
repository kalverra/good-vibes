# Task 6

## Done

- `lane.finalReview` now runs one re-ask turn per reviewer that left a listed doc without a readable verdict, in one
  parallel batch, each on the reviewer's own `reviewer-N-final` session. The embedded `prompts/final-reviewer-docs.md`
  names the missing docs with their changed paths, the full diff, and `final-review-N-docs.md`; the run view ignores
  that file when it looks for the newest final verdict.
- A re-ask answer is parsed only for `## Docs checked` and merged into that reviewer's doc verdicts before
  `checkReviewTree` and the gate decision. Its verdict front matter, `## Intent`, `## Good`, and `## Bad` are ignored,
  so it cannot change the reviewer's approve or changes answer.
- A doc still missing after the re-ask stays out of the reviewer's doc verdicts (the phase-5 record will call that
  `not judged`) and adds one issue per reviewer: `[Docs] reviewer N gave no verdict for <paths>; check them against the
  diff`. A stale re-ask answer becomes the same `[Docs]` issue a fresh verdict does.
- `reviewerTurn` gained `agent` and `docsOnly`, so a re-ask keeps its reviewer's event number and usage/step kind while
  the batch reads only doc verdicts from its file.
- `docs/concepts/orchestrated-runs.md` describes the re-ask, the missing-doc issue, and the new run-folder files;
  `docs/reference/config.md` says the re-ask prompt is embedded and not configurable; the **Doc verdict** glossary term
  now says a missing verdict is re-asked once before it becomes an issue.

## Deviations

None. The design did not name the run-view filter, which is an additive fix, not a change to the approach.

## Open issues

- `GateVerdict.Docs` is still not saved. Phase 5 owns it, along with `GateState.Impact`/`Checked`, `summary.md`, and the
  ADR section; a missing doc today is represented only by its absence from `Verdict.Docs` plus the issue.
- The re-ask is a second turn with `StepFinalReview`, so anything that counts "final review turns" counts it too. The
  run view's newest-verdict lookup excludes `final-review-<n>-docs.md`; other consumers that learn a review path from a
  step output rather than the folder should get the same filter if one is added.
- A custom template that renders `.ImpactDocs` gets the same re-ask even if its wording asks for a different verdict
  shape. Unreadable lines are re-asked and then become the missing-doc issue, as the design specifies.

## Next-phase notes

- Phase 5 can fill `GateVerdict.Docs` in `gateVerdicts`; by approval time a reviewer either judged every impact doc or
  the gate raised the missing-doc issue, so an absent `DocVerdict` for a listed path means `not judged`.
- `docs.ImpactDoc.Detail()` still renders both the initial prompt bullet and the re-ask bullet, so the two stay in step.
- The re-ask prompt template is `promptSet.finalReviewerDocs`, loaded from the embedded file with no override path.
