# Phase 3: Phase 3: Add the final gate docs pass

## Done

### Task 4: Add the docs pass turn with `prompts/final-docs.md`, the `docs-final` session, `final-docs-r<k>` files, the `implement.final.docs_pass` key, and verdict merging through `applyDocVerdicts`, `missingDocIssues`, and the re-ask. Docs: update the final gate section of `docs/concepts/orchestrated-runs.md` and the key in `docs/reference/config.md`.

- Added `prompts/final-docs.md` and a docs pass that runs after the code reviewers, using the first final reviewer's role in a `docs-final` session.
- It writes `final-docs-r<k>.md` and `final-docs-r<k>.log`, re-asks missing listed docs once as `final-docs-r<k>-docs.md`, and merges its verdict with the label `docs:<spec>`.
- Added `implement.final.docs_pass`, defaulted to `true`, and carried it through the run policy.
- Updated the final gate section of `docs/concepts/orchestrated-runs.md` and the generated key table plus final-gate prose in `docs/reference/config.md`.
- Added config, prompt, and fake-run tests for the pass and its re-ask.

### Task 5: Drop the docs map, touched docs, impact list, doc rules, and the `Docs` rank from the default `final-reviewer.md`, and teach `analyze` to parse `final-docs-r<k>.md`. Amend `GLOSSARY.md`: **Impact list** and **Doc verdict** name the docs pass as the judge. Amend `ARCHITECTURE.md`: add the docs pass to the reviewer roles in the Lenses diagram and the invariant on who keeps docs true. Amend the README flow diagram so the docs pass judges doc impact and the worker writes "code, tests, named docs".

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

### Task 4

- `missingDocIssues` used a range index that `gosec` flagged in the lint check. Switched it to a local pointer so the check passes; behavior is unchanged.
- The shared doc re-ask template now prints only the reviewer label when the number is zero, so the docs pass re-ask does not read as "final reviewer 0".
- The config reference had no room for the new row and prose, so I trimmed that paragraph instead of raising its budget.

### Task 5

- The design named only the fields, doc rules, and rank to drop. I also removed the default template's dead
  `## Docs checked` instruction, since no default section can reference it.
- The prior task notes left the living-docs **Stay true** row, the **Doc impact** run bullet, and the `docs` skill
  crediting the final reviewer. Updated them with the other doc edits because this task makes them wrong.
- Added a run test that a custom template rendering `.ImpactDocs` merges its verdicts beside the docs pass, per the
  design's verification.
- Corrected the design's `docs_pass = false` sentence: with the new default, false leaves docs to a custom template, not
  to the old default.

## Open issues

### Task 4

- Until Task 5 drops docs from the default `final-reviewer.md`, a default run lets both the code reviewers and the docs pass judge the impact list. Duplicate verdicts are harmless, but the code reviewer is still held to doc verdicts in this phase.
- `RunSettings` does not save `docs_pass`; a resume reads it from config. The design does not require saving it, but a changed config can change a resumed run's docs-pass behavior.
- The Reviewer prompts section of `docs/concepts/orchestrated-runs.md` still says the final reviewer template receives `.DocsMap`, `.TouchedDocs`, and `.ImpactDocs`. That remains true for custom templates; Task 5 owns removing the default's use of them.

### Task 5

- `RunSettings` still does not save `docs_pass`; a resume reads it from config, so changing the config changes a
  resumed run's docs-pass behavior.
- `runview` still surfaces only a code reviewer's final verdict. A round whose only final verdict is the docs pass is not
  shown as a review in `status`.
- `analyze` clusters by normalized rule text, so a docs finding and a code finding that say the same thing cluster
  together; each finding keeps its own reviewer label.

## Next-phase notes

### Task 4

- Task 5 drops the docs map, touched docs, impact list, doc rules, and `Docs` rank from the default `final-reviewer.md`, which makes `finalDocsAsked` false there and leaves the docs pass as the only doc judge by default.
- Task 5 also teaches `analyze` to read `final-docs-r<k>.md` as final scope, reviewer 0, round `k`.
- The custom-template path is intact: a template that still renders `.ImpactDocs` gets its verdicts merged beside the docs pass.
- `TestDefaultFinalDocsTemplate` and the two `TestRunFinalDocsPass*` tests cover the new prompt and pass/re-ask flow.

### Task 5

- Phase 4 (generated docs) is independent of this task. The docs pass and code-reviewer paths are unchanged for
  generated regions beyond what Phase 4 adds.
- A custom final reviewer template that still renders `.ImpactDocs` stays on the doc re-ask path; the embedded default
  does not, and `TestDefaultFinalReviewerTemplateOmitsDocs` pins that.
- After editing the shipped `docs` skill, `good-vibes update` reports the repo copy unchanged, so the template and
  `.agents/skills/` copy agree.

## Files touched

- `.agents/skills/gv-docs/SKILL.md`
- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `README.md`
- `docs/concepts/living-docs.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/analyze/analyze_test.go`
- `internal/analyze/finding.go`
- `internal/analyze/finding_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/final.go`
- `internal/orchestrate/policy.go`
- `internal/orchestrate/policy_test.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-docs.md`
- `internal/orchestrate/prompts/final-reviewer-docs.md`
- `internal/orchestrate/prompts/final-reviewer.md`
- `internal/orchestrate/review.go`
- `internal/orchestrate/run_test.go`
- `internal/templates/files/skills/docs/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix 400ms, lint 3.5s, markdown 0s, test 1m32.4s, test-runs 1m43.3s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
