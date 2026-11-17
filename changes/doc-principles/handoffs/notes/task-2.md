# Task 2 handoff

## Done

- `docs.FrontMatter` drops `sources` and `last_verified`; `Doc.Retired`, `internal/docs/retired.go`, the `retired` rule,
  and `FixRetired` are gone. Strict decoding now rejects either key, so `Load` fails and lint reports one `front-matter`
  finding whose message names the key.
- `docs lint` has no `--fix` flag left to run, so the command, its help, and its examples lost it, and
  `docs/reference/commands.md`'s generated command row was regenerated without `[--fix]`.
- Removed the retired-keys text from `docs/concepts/living-docs.md` (front matter paragraph),
  `docs/reference/doc-front-matter.md` (the `## Retired keys` section and the lint-list bullet), and
  `docs/reference/commands.md` (the linter sentence and the `--fix` sentence). The `--fix` example line is also gone from
  `README.md`.
- Tests: the `TestLintRules` case became `retired key`, expecting `front-matter` with `sources` in the message;
  `TestFixRetired` is deleted; `TestDocsLintFixRemovesRetiredKeys` became `TestDocsLintRejectsRetiredKeys`.
  `validDoc`, `TestFixRetired`'s neighbours, and `done_test` lost the removed field, and `templates_test` now asserts the
  rendered doc templates carry neither key.
- Checked every doc and template for the keys: no front matter or template has one. Only ADR prose names them
  (`doc-impact-review`, `doc-coverage`, `adr-close-out`), which stays as history.

## Deviations

- The task deletes `FixRetired` but not the flag that called it. A `--fix` flag with no fixer would be a no-op, so the
  flag, its registration, help, and example went too. Task 3 adds both back with `FixSummaries`.
- Removed the whole `## Retired keys` section from `docs/reference/doc-front-matter.md`, including its closing paragraph
  about a doc being re-read. That paragraph contrasted with `last_verified`; the doc-impact rule it described lives in
  `docs/concepts/living-docs.md#doc-impact`.
- `internal/templates/templates_test.go` asserted `doc.Meta.LastVerified` was empty. The field is gone, so the test now
  asserts the rendered template text holds neither key; the strict load that precedes it already fails on the key.

## Open issues

- `docs lint --all` still errors on the five ADR summaries task 1 found; `docs lint` warns and exits 0. Task 3 repairs
  them.
- A project that never ran the old `docs lint --fix` now fails to load every doc that still has one of the keys, with
  `field sources not found in type docs.FrontMatter`. The design accepts the break; the error names the key, and the only
  repair is deleting the line by hand until task 3 ships a fixer.
- Between this task and task 3 the CLI has no fix path at all. Nothing in the repo calls it, but do not tag or release
  from this state.

## Next-phase notes

- Task 3 must register `--fix` again, wire `FixSummaries` as its only action, update the `docs lint` `Long` and `Example`,
  regenerate the `commands-docs` region in `docs/reference/commands.md`, write the `--fix` sentence there, and restore a
  `--fix` line in `README.md`'s docs command list.
- `TestDocsLintRejectsRetiredKeys` in `internal/cli/cli_test.go` is the CLI-level check that a `sources` doc fails; a
  `--fix`-on-an-ADR test belongs beside it in task 3.
- The yaml error message includes `line N: field sources not found...`, so any assertion should match the key name, not
  the whole message.
