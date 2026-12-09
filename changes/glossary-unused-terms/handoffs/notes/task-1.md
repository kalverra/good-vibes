# Task 1 notes

## Done

- Added `MaxEntryWords` / `max_entry_words` to `config.HighLevelDoc`, rejected negative values in `Validate`, and set the
  default to 60 for the glossary and 0 for architecture and readme.
- Added the `entries-length` warning in `lintHighLevelDoc`: it cuts each entry at `_Avoid:_`, counts `strings.Fields`, and
  always reports at warn level so a changed glossary does not turn the finding into an error.
- Registered `entries-length` in `docs.LintRules`, regenerated `docs/reference/config.md` and
  `docs/reference/doc-front-matter.md`, and added tests for the cap, the zero off switch, file-guarded docs, and severity.

## Deviations

None in the feature. The gate required two unrelated Markdown fixes: the closed-change link in this proposal now points
at the `trim-high-level-docs` ADR instead of its deleted change folder, and two links in that ADR now resolve beside the
file. `rumdl` reflowed both files.

## Open issues

- `docs lint --all` still shows two pre-existing warnings outside this task: a short summary in
  `docs/decisions/release/build-version.md` and the orchestration area over its ADR cap.

## Next-phase notes

- Add `entries-unused` to `docs.LintRules` after `entries-length`, then regenerate the rule reference again.
- `highLevelConfig()` in `internal/docs/docs_test.go` now gives the test glossary `MaxEntryWords: 60`, so later tests may
  rely on that default.
- The generated config reference now documents `max_entry_words`; keep the `docgen:keys` row and the defaults example in
  step when the key changes.

## Commit

feat(docs): cap glossary entry length

A glossary only helps when a reader can scan it. Warning when one definition runs
past 60 words keeps entries short without blocking real terms.
