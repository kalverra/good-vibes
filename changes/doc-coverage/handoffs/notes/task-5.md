# Task 5

## Done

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

## Deviations

None.

## Open issues

- A reviewer that omits a listed doc, or writes an unreadable bullet, is not re-asked yet. With the default template the
  gate can still approve on silence; the next task adds the re-ask and the one issue per reviewer for docs still
  missing.
- `GateVerdict` does not carry `Docs` yet, and `GateState.Impact`/`Checked`, `summary.md`, and the ADR section belong to
  phase 5.
- After this change the final prompt's instructions always contain the literal text `## Docs checked` and
  `## Docs to check`. Tests that check a section is absent should assert on its body or a newline-terminated heading,
  not the bare heading text.

## Next-phase notes

- The re-ask belongs between `runReviewers` returning and `applyDocVerdicts` in `lane.finalReview`. `impactDocs`, the
  per-reviewer `Verdict.Docs`, and `l.r.prompts.finalDocsAsked` are already in hand there; `GateVerdict.Docs` can be
  filled in `gateVerdicts`.
- `docs.ImpactDoc.Detail()` now renders the prompt and `good-vibes docs impact` line, so both stay in step.
- The embedded template asks for doc verdicts, so `promptSet.finalDocsAsked` is true unless an override replaces it.
