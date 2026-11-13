# Phase 1: Phase 1: Add high-level docs to config, docs, and init

## Done

### Task 1: Add `docs.high_level.<name>` with path, template, required sections, and guard to config and defaults; scan and lint configured files as built-in types, with diagram sections, the prose cap, and the entries format check for `guard = "entries"`; list them first in `llms.txt`; update `docs/reference/config.md` and `docs/reference/doc-front-matter.md`

- Added `docs.high_level.<name>` to config and defaults, with `architecture` (`ARCHITECTURE.md`) and `glossary`
  (`GLOSSARY.md`). Each table has `path`, `template`, `required_sections`, `diagram_sections`, `max_prose_lines`, and
  `guard`.
- Validation rejects absolute or escaping paths, unknown guards, negative prose caps, empty names, and two names that
  share a path. An omitted guard defaults to `file`; an empty path turns the doc off.
- `Tree.Scan` loads each configured file that exists as one extra doc with its table name as the type. A missing file
  is skipped, and a file that lives inside `docs.root` is not loaded twice.
- Lint treats those types as built in: no folder rule, plus required sections, a Mermaid fence in each diagram section,
  the prose cap outside code fences, and the entries format check (unique terms ignoring case, each with a definition)
  for `guard = "entries"`.
- `llms.txt` writes a `## High-level` group first, then the type groups. `nav.json` still groups high-level docs by type.
- Updated `docs/reference/config.md` and `docs/reference/doc-front-matter.md`, and added tests for config, scan, lint,
  index order, and the two new markdown helpers.

### Task 2: Add the architecture and glossary templates and have `init` write each when missing; name both in the managed `AGENTS.md` block; update `docs/reference/commands.md` and `docs/concepts/living-docs.md`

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

### Task 1

- **Config order for `llms.txt`.** TOML tables decode to maps, so the order in the file is not recoverable. High-level
  docs are listed in sorted name order instead, which is deterministic and puts `architecture` before `glossary`.
- **Entries parser stays unexported.** `lintEntries` in `internal/docs/lint.go` covers the format check. Phase 2's
  `Entries`/`AmendedEntries` should move or wrap it so lint and the guard share one parser.
- **Repo glossary warning.** `GLOSSARY.md` existed without front matter. Turning on the default `glossary` table makes
  it a scanned high-level doc, so `good-vibes docs lint` now reports one warning for it. Left untouched for phase 3,
  which rewrites the file.

## Open issues

### Task 1

- No `ARCHITECTURE.md` or `GLOSSARY.md` template is embedded yet, and `init` does not write either. Those are the next
  task in this phase. The defaults already name the expected templates (`architecture.md`, `glossary.md`).
- Guards are config and lint shape only. `check`, `amends`, and the final gate are phase 2.
- `docs template <type>` still only prints `docs.types` templates; high-level docs use their configured path instead.

### Task 2

- Guards are still phase 2. The docs describe the intended amend behavior before `amends` and `check` enforce it.
- The repo's `GLOSSARY.md` still has no front matter, so `good-vibes docs lint` reports one warning. Phase 3 rewrites
  that file.
- `good-vibes docs template <type>` still prints only `docs.types` templates. High-level docs use their configured
  `path` and `template` through `init`.

## Next-phase notes

### Task 1

- Phase 1 task 2: add `internal/templates/files/architecture.md` and `glossary.md`; `init` should write each configured
  `path` when missing, using `template`. The `AGENTS.md` block and `docs/reference/commands.md` updates belong there.
- Phase 2: export `Entries`/`AmendedEntries` from the parser used by `lintEntries`; keep the same whitespace and fence
  handling so lint and the guard agree.
- Phase 3: the architecture doc's sections must match the default required and diagram sections exactly (`Overview`,
  `Code map`, `Invariants`, `Cross-cutting concerns`), and the prose cap is 10 lines per section outside fences.

### Task 2

- Phase 2: export the entries parser from the code behind `lintEntries`, then add `amends` and the guard. Lint and the
  guard must agree on whitespace and fence handling.
- Phase 3: use these templates as the target shape. The architecture sections match the defaults exactly, and the
  glossary's fenced example lets an empty glossary lint cleanly; the repo doc needs real entries.
- If a project names a template that is not embedded and its file already exists, `init` skips it without rendering. If
  the file is missing, `init` fails with a `render docs.high_level.<name> template` error.

## Files touched

- `AGENTS.md`
- `docs/concepts/living-docs.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/cli/cli_test.go`
- `internal/cli/init.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/docs_test.go`
- `internal/docs/index.go`
- `internal/docs/lint.go`
- `internal/docs/tree.go`
- `internal/markdown/markdown.go`
- `internal/markdown/markdown_test.go`
- `internal/templates/files/agents.md`
- `internal/templates/files/architecture.md`
- `internal/templates/files/glossary.md`
- `internal/templates/testdata/golden/agents.md`
- `internal/templates/testdata/golden/architecture.md`
- `internal/templates/testdata/golden/glossary.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 9.2s, test 1m6.3s, docs 600ms; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
