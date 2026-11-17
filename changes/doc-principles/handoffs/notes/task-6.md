# Task 6 handoff

## Done

- `config.DocType` has `DiagramSections []string` under `diagram_sections`, empty by default; `Load` decodes it and the
  config key table lists it.
- The diagram loop left `lintHighLevelDoc` for `lintDiagrams(body, required, diagramSections, add)`. `lintDoc` calls it
  for docs-tree types right after `lintSections`, and `lintHighLevelDoc` calls it with its own config. A missing listed
  section is one `section` finding (the section rule owns it when it is also required); a section with no Mermaid fence
  is a `diagram` finding. Messages are unchanged.
- Docs: `docs/reference/config.md` has the key row and a `diagram_sections` paragraph under **Doc types**.
  `docs/reference/doc-front-matter.md` names the rule under **Doc types**, in the lint list, and in the paragraph on
  which rules are off by default.
- Tests: `TestLintDiagrams` pins the missing section, the required-and-diagram section reported once, a text fence, a
  Mermaid fence, and an empty list. `TestLoadAllowsNewDocTypes` pins the decoded list and the zero default.

## Deviations

None.

## Open issues

- High-level docs still accept `diagram_sections` list entries that name sections no doc has; that was true before this
  task and is unchanged. Doc types behave the same way.
- A `diagram` finding has no config toggle of its own. It follows `docs.lint.changed` and `docs.lint.existing` like the
  rest of the shape rules.

## Next-phase notes

- Phase 5 turns the rule on for `concept` with `diagram_sections = ["Overview"]`. Each concept doc then needs an
  `## Overview` with a Mermaid fence, and those lines count against `max_lines`.
- `lintDiagrams` takes the required-section list only to avoid reporting the same missing heading twice. A later rule
  that needs a Mermaid fence elsewhere can call it with the same arguments.
