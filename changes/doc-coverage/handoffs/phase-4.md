# Phase 4: Phase 4: Make the final reviewer judge each doc

## Done

### Task 5: Add `.ImpactDocs` to the final reviewer prompt on every turn, the `## Docs to check` section and summary-fallback wording in `prompts/final-reviewer.md`, the `## Docs checked` parse into `Verdict.Docs`, and the stale-verdict `[Docs]` issue, enforced only when the template source renders `.ImpactDocs`; update the final gate and prompt override text in `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md`, the run bullet of the Doc impact section in `docs/concepts/living-docs.md`, and add the **Doc verdict** term to `GLOSSARY.md`

- The final reviewer prompt now carries `ImpactDocs` on every turn, fresh or resumed, and `finalDocs` builds the list from
  the same scan and `ChangedSince` call as the docs map.
- The default `prompts/final-reviewer.md` adds `## Docs to check` before `## Docs`, makes the map summaries the fallback,
  and shows the `## Docs checked` verdict shape.
- `ParseVerdict` reads `## Docs checked` bullets into `Verdict.Docs` as `DocVerdict` values, with backticks, dash, colon,
  and continuation lines supported.
- `applyDocVerdicts` sorts each reviewer's verdicts, drops docs not on the list, and turns a stale doc into one
  `[Docs] <path> — <reason>` issue. It runs only when the final reviewer template source contains `.ImpactDocs`; an
  override without it keeps today's behavior and records no doc verdicts.
- `docs/concepts/orchestrated-runs.md`, `docs/reference/config.md`, the run bullet in `docs/concepts/living-docs.md`,
  and the **Doc verdict** term in `GLOSSARY.md` describe the list, the opt-in, and the verdict section.

### Task 6: Re-ask a reviewer that left listed docs without a readable verdict: one turn per reviewer per round on its own session with `prompts/final-reviewer-docs.md`, writing `final-review-N-docs.md`, merged into its doc verdicts before `checkReviewTree` and the gate decision; docs still missing become one `[Docs]` issue per reviewer and are marked `not judged`; describe the re-ask in the final gate section of `docs/concepts/orchestrated-runs.md`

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

### Task 6

None. The design did not name the run-view filter, which is an additive fix, not a change to the approach.

## Open issues

### Task 5

- A reviewer that omits a listed doc, or writes an unreadable bullet, is not re-asked yet. With the default template the
  gate can still approve on silence; the next task adds the re-ask and the one issue per reviewer for docs still
  missing.
- `GateVerdict` does not carry `Docs` yet, and `GateState.Impact`/`Checked`, `summary.md`, and the ADR section belong to
  phase 5.
- After this change the final prompt's instructions always contain the literal text `## Docs checked` and
  `## Docs to check`. Tests that check a section is absent should assert on its body or a newline-terminated heading,
  not the bare heading text.

### Task 6

- `GateVerdict.Docs` is still not saved. Phase 5 owns it, along with `GateState.Impact`/`Checked`, `summary.md`, and the
  ADR section; a missing doc today is represented only by its absence from `Verdict.Docs` plus the issue.
- The re-ask is a second turn with `StepFinalReview`, so anything that counts "final review turns" counts it too. The
  run view's newest-verdict lookup excludes `final-review-<n>-docs.md`; other consumers that learn a review path from a
  step output rather than the folder should get the same filter if one is added.
- A custom template that renders `.ImpactDocs` gets the same re-ask even if its wording asks for a different verdict
  shape. Unreadable lines are re-asked and then become the missing-doc issue, as the design specifies.

## Next-phase notes

### Task 5

- The re-ask belongs between `runReviewers` returning and `applyDocVerdicts` in `lane.finalReview`. `impactDocs`, the
  per-reviewer `Verdict.Docs`, and `l.r.prompts.finalDocsAsked` are already in hand there; `GateVerdict.Docs` can be
  filled in `gateVerdicts`.
- `docs.ImpactDoc.Detail()` now renders the prompt and `good-vibes docs impact` line, so both stay in step.
- The embedded template asks for doc verdicts, so `promptSet.finalDocsAsked` is true unless an override replaces it.

### Task 6

- Phase 5 can fill `GateVerdict.Docs` in `gateVerdicts`; by approval time a reviewer either judged every impact doc or
  the gate raised the missing-doc issue, so an absent `DocVerdict` for a listed path means `not judged`.
- `docs.ImpactDoc.Detail()` still renders both the initial prompt bullet and the re-ask bullet, so the two stay in step.
- The re-ask prompt template is `promptSet.finalReviewerDocs`, loaded from the embedded file with no override path.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/living-docs.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/cli/docs_cmds.go`
- `internal/docs/coverage.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-reviewer-docs.md`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/review.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/session.go`
- `internal/runview/review.go`
- `internal/runview/runview_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: lint 5.5s, test 43.9s, docs 1.5s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
