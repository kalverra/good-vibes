# Task 1 notes

## Done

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

## Deviations

- **Config order for `llms.txt`.** TOML tables decode to maps, so the order in the file is not recoverable. High-level
  docs are listed in sorted name order instead, which is deterministic and puts `architecture` before `glossary`.
- **Entries parser stays unexported.** `lintEntries` in `internal/docs/lint.go` covers the format check. Phase 2's
  `Entries`/`AmendedEntries` should move or wrap it so lint and the guard share one parser.
- **Repo glossary warning.** `GLOSSARY.md` existed without front matter. Turning on the default `glossary` table makes
  it a scanned high-level doc, so `good-vibes docs lint` now reports one warning for it. Left untouched for phase 3,
  which rewrites the file.

## Open issues

- No `ARCHITECTURE.md` or `GLOSSARY.md` template is embedded yet, and `init` does not write either. Those are the next
  task in this phase. The defaults already name the expected templates (`architecture.md`, `glossary.md`).
- Guards are config and lint shape only. `check`, `amends`, and the final gate are phase 2.
- `docs template <type>` still only prints `docs.types` templates; high-level docs use their configured path instead.

## Next-phase notes

- Phase 1 task 2: add `internal/templates/files/architecture.md` and `glossary.md`; `init` should write each configured
  `path` when missing, using `template`. The `AGENTS.md` block and `docs/reference/commands.md` updates belong there.
- Phase 2: export `Entries`/`AmendedEntries` from the parser used by `lintEntries`; keep the same whitespace and fence
  handling so lint and the guard agree.
- Phase 3: the architecture doc's sections must match the default required and diagram sections exactly (`Overview`,
  `Code map`, `Invariants`, `Cross-cutting concerns`), and the prose cap is 10 lines per section outside fences.
