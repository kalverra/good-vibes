# Task 4: Add the final gate docs pass

## Done

- Added `prompts/final-docs.md` and a docs pass that runs after the code reviewers, using the first final reviewer's role in a `docs-final` session.
- It writes `final-docs-r<k>.md` and `final-docs-r<k>.log`, re-asks missing listed docs once as `final-docs-r<k>-docs.md`, and merges its verdict with the label `docs:<spec>`.
- Added `implement.final.docs_pass`, defaulted to `true`, and carried it through the run policy.
- Updated the final gate section of `docs/concepts/orchestrated-runs.md` and the generated key table plus final-gate prose in `docs/reference/config.md`.
- Added config, prompt, and fake-run tests for the pass and its re-ask.

## Deviations

- `missingDocIssues` used a range index that `gosec` flagged in the lint check. Switched it to a local pointer so the check passes; behavior is unchanged.
- The shared doc re-ask template now prints only the reviewer label when the number is zero, so the docs pass re-ask does not read as "final reviewer 0".
- The config reference had no room for the new row and prose, so I trimmed that paragraph instead of raising its budget.

## Open issues

- Until Task 5 drops docs from the default `final-reviewer.md`, a default run lets both the code reviewers and the docs pass judge the impact list. Duplicate verdicts are harmless, but the code reviewer is still held to doc verdicts in this phase.
- `RunSettings` does not save `docs_pass`; a resume reads it from config. The design does not require saving it, but a changed config can change a resumed run's docs-pass behavior.
- The Reviewer prompts section of `docs/concepts/orchestrated-runs.md` still says the final reviewer template receives `.DocsMap`, `.TouchedDocs`, and `.ImpactDocs`. That remains true for custom templates; Task 5 owns removing the default's use of them.

## Next-phase notes

- Task 5 drops the docs map, touched docs, impact list, doc rules, and `Docs` rank from the default `final-reviewer.md`, which makes `finalDocsAsked` false there and leaves the docs pass as the only doc judge by default.
- Task 5 also teaches `analyze` to read `final-docs-r<k>.md` as final scope, reviewer 0, round `k`.
- The custom-template path is intact: a template that still renders `.ImpactDocs` gets its verdicts merged beside the docs pass.
- `TestDefaultFinalDocsTemplate` and the two `TestRunFinalDocsPass*` tests cover the new prompt and pass/re-ask flow.

## Commit

feat(orchestrate): add the final gate docs pass

Doc judgment was mixed into the code reviewer, so a long code review could crowd out the docs or skip them. Give each final round one docs-only turn that owns the impact list and touched docs, and let its verdict merge with the code verdicts.
