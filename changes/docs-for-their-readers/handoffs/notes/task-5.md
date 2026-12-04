# Task 5

## Done

- The default `final-reviewer.md` no longer renders the docs map, touched docs, impact list, doc rules, or the `Docs`
  rank, and `finalDocsAsked` is false for it.
- `analyze.parseReviewName` reads `final-docs-r<k>.md` as final scope, round `k`, reviewer 0; a test proves a docs-pass
  finding is counted with its own reviewer label.
- `GLOSSARY.md` now names the docs pass as the judge of the impact list and doc verdicts.
- `ARCHITECTURE.md` lists the docs pass in the Lenses diagram and states the invariant that it judges doc impact while
  a custom template can still ask a code reviewer.
- The README flow and Document section, `docs/concepts/orchestrated-runs.md`, `docs/concepts/living-docs.md`, and the
  `docs` skill now name the docs pass instead of the final reviewer.

## Deviations

- The design named only the fields, doc rules, and rank to drop. I also removed the default template's dead
  `## Docs checked` instruction, since no default section can reference it.
- The prior task notes left the living-docs **Stay true** row, the **Doc impact** run bullet, and the `docs` skill
  crediting the final reviewer. Updated them with the other doc edits because this task makes them wrong.
- Added a run test that a custom template rendering `.ImpactDocs` merges its verdicts beside the docs pass, per the
  design's verification.
- Corrected the design's `docs_pass = false` sentence: with the new default, false leaves docs to a custom template, not
  to the old default.

## Open issues

- `RunSettings` still does not save `docs_pass`; a resume reads it from config, so changing the config changes a
  resumed run's docs-pass behavior.
- `runview` still surfaces only a code reviewer's final verdict. A round whose only final verdict is the docs pass is not
  shown as a review in `status`.
- `analyze` clusters by normalized rule text, so a docs finding and a code finding that say the same thing cluster
  together; each finding keeps its own reviewer label.

## Next-phase notes

- Phase 4 (generated docs) is independent of this task. The docs pass and code-reviewer paths are unchanged for
  generated regions beyond what Phase 4 adds.
- A custom final reviewer template that still renders `.ImpactDocs` stays on the doc re-ask path; the embedded default
  does not, and `TestDefaultFinalReviewerTemplateOmitsDocs` pins that.
- After editing the shipped `docs` skill, `good-vibes update` reports the repo copy unchanged, so the template and
  `.agents/skills/` copy agree.

## Commit

Move doc judgment from final reviewer to docs pass

The docs pass now owns every doc judgment, so the default code reviewer no longer carries a docs map, impact list, or
doc rules. Analyze reads the docs pass verdict so its findings stay countable, and the high-level docs name the new
judge.
