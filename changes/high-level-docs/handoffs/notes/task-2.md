# Task 2 notes

## Done

- Added embedded `architecture.md` and `glossary.md` starters. The architecture template has the four default sections,
  each with a starter Mermaid diagram and a caption prompt; the glossary template explains the one-heading-per-term
  format with a fenced example that lint ignores.
- `init` now writes every configured high-level doc whose path is set and whose file is missing, using its `template`,
  with the table name as the id and type. Existing copies are skipped unless `--force`; an empty path or template is
  skipped.
- The managed `AGENTS.md` block, in both the template and this repo's copy, names `ARCHITECTURE.md` and `GLOSSARY.md`
  and states when a change must amend each.
- Updated `docs/reference/commands.md` and `docs/concepts/living-docs.md`, and added init tests for the default docs,
  skipping hand-edited copies, a custom path, and a turned-off doc.

## Deviations

None.

## Open issues

- Guards are still phase 2. The docs describe the intended amend behavior before `amends` and `check` enforce it.
- The repo's `GLOSSARY.md` still has no front matter, so `good-vibes docs lint` reports one warning. Phase 3 rewrites
  that file.
- `good-vibes docs template <type>` still prints only `docs.types` templates. High-level docs use their configured
  `path` and `template` through `init`.

## Next-phase notes

- Phase 2: export the entries parser from the code behind `lintEntries`, then add `amends` and the guard. Lint and the
  guard must agree on whitespace and fence handling.
- Phase 3: use these templates as the target shape. The architecture sections match the defaults exactly, and the
  glossary's fenced example lets an empty glossary lint cleanly; the repo doc needs real entries.
- If a project names a template that is not embedded and its file already exists, `init` skips it without rendering. If
  the file is missing, `init` fails with a `render docs.high_level.<name> template` error.
