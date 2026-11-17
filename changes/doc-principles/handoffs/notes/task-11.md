# Task 11 notes

## Done

- Added `docs/reference/change-files.md`: the proposal front matter field table, the syntax and checks for
  `depends_on`, `tickets`, `amends`, and `effort`, the design TODO grammar with a task example, the `Parallel:` group
  grammar and rules, and the `Effort:` grammar with the three-level rubric and inheritance rules.
- Cut `docs/concepts/change-lifecycle.md` from 222 to 131 lines by replacing its YAML and Markdown examples with short
  idea-level prose and links to the new reference. The `## Proposal front matter`, `### Parallel groups`, and
  `### Effort ratings` headings stay, so existing links to them still resolve.
- Moved the `good-vibes:unchecked` marker example out of `docs/concepts/living-docs.md` into a new `## Markers` section
  of `docs/reference/doc-front-matter.md`, and pointed the concept at it.
- Repointed the two links in `docs/concepts/orchestrated-runs.md` and the `amends` link in
  `docs/reference/commands.md` from the old concept anchors to the reference where the detail now lives.
- `docs index` added `Change files` to `docs/llms.txt` under `## Reference`; `docs lint`, `docs lint --all`,
  `go test ./internal/docs/ ./internal/markdown/`, and `rumdl check docs/reference/change-files.md` pass.

## Deviations

- None. The extra link fixes keep existing references true after the move.

## Open issues

- None.

## Next-phase notes

- The next task sets the default budgets and `diagram_sections = ["Overview"]` on `concept`, then adds an Overview
  Mermaid diagram to all four concept docs. `change-lifecycle` now has no fences at all, so its Overview diagram will be
  the only one, as the design's "no fence but Mermaid" check expects.
- `docs/reference/change-files.md` is a reference doc, so the design's reference budget (600 lines, no span cap, any
  fence) applies. It is about 200 lines and needs no override.
