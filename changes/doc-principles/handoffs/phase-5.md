# Phase 5: Phase 5: Principles and default budgets

## Done

### Task 10: Write the five principles, each split into what code checks and what the writer judges, in a `## Principles` section of `docs/concepts/living-docs.md` and in the `docs` skill (both copies and the golden file), with the skill's concept-diagram rule reworded to name the `diagram` finding

- Added `## Principles` to `docs/concepts/living-docs.md` near the top: one intro paragraph, a five-row table with
  "Principle", "Code checks", and "You judge" columns, and a closing paragraph pointing a doc that trips a check at
  either making it true or adding a `budget` override with a reason.
- Added the same five principles to the `docs` skill as a `## Principles` section with one numbered item each, naming
  the findings that check it (`budget-lines`, `budget-spans`, `hand-table`, `budget-fences`, `names-path`,
  `names-<vocab>`, `summary`) and what to do about each.
- Reworded the skill's concept-diagram rule to name the findings: a missing Overview is a `section` finding, and an
  Overview with no Mermaid fence is a `diagram` finding.
- Kept `.agents/skills/docs/SKILL.md`, `internal/templates/files/skills/docs/SKILL.md`, and
  `internal/templates/testdata/golden/skills/docs/SKILL.md` byte-identical.
- `good-vibes docs lint`, `go test ./internal/templates/ ./internal/docs/ ./internal/markdown/`, and `docs index` pass.

### Task 11: Move `docs/concepts/change-lifecycle.md`'s YAML and Markdown examples, with the field and grammar detail they show, into a new `docs/reference/change-files.md` (proposal front matter fields and the TODO, `Parallel:`, and `Effort:` grammar), link it from the concept, and run `docs index`; move the marker example out of `docs/concepts/living-docs.md` into `docs/reference/doc-front-matter.md`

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

### Task 12: Set the default budgets and `diagram_sections = ["Overview"]` on `concept` from the design's table in `internal/config/defaults.toml`; write an `## Overview` with a high-level Mermaid diagram into `change-lifecycle`, `implement-sessions`, `living-docs`, and `orchestrated-runs`; add budget overrides with reasons to `docs/concepts/orchestrated-runs.md`, `docs/guides/herdr.md`, and `docs/reference/config.md`, or trim one under its limit; confirm `docs lint --all` reports no `budget-*`, `diagram`, or `section` finding; update the defaults in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`

- Set the design's budgets in `internal/config/defaults.toml`: `concept` 250 lines, 60 spans per 100, Mermaid fences
  only, and a diagram in Overview; `guide` 300 lines and 60 spans; `runbook` 200 lines and 60 spans; `reference` 600
  lines; `decision` none.
- Added an `## Overview` with a high-level Mermaid diagram to `change-lifecycle`, `implement-sessions`, `living-docs`,
  and `orchestrated-runs`. `living-docs` lost its hand-written `markdown` snippet, which now links to the config
  reference instead, so every concept doc uses Mermaid alone.
- Added reasoned overrides: `orchestrated-runs` at 1200 lines, 70 spans per 100, and `toml`, `sh`, and `markdown`
  fences; `herdr` at 500 lines; `config` at 760 lines. Trimmed `change-lifecycle` under the span cap with no override.
- Documented the built-in budgets in `docs/reference/config.md` and `docs/reference/doc-front-matter.md`, including a
  per-type defaults table and the `concept` Overview rule; the generated key table now reads `per type`.
- Updated the tests that assumed concept docs have no diagram and built-in types have no budget. `docs lint --all`,
  `docs generate --check`, `check`, and `go test ./...` pass.

## Deviations

### Task 10

- The design's table says principle 4 checks "generated drift"; it appears once in principle 2 and once in principle 4,
  matching the design. The judge column is shortened to "Does the prose match the code?" to stay under the 120-column
  Markdown limit. No behavior changes.
- The skill names `names-<vocab>` for the vocabulary findings rather than "vocab names", so a reader can grep the rule.

### Task 11

- None. The extra link fixes keep existing references true after the move.

### Task 12

- The design measured `living-docs` with a `markdown` fence and still planned `mermaid` as the only concept fence. The
  generated-region snippet moved out of the concept to `docs/reference/config.md#generated-doc-regions` rather than
  adding a second override, so the concept rule stays as designed.
- Task 11 cut `change-lifecycle` from 222 to 131 lines by removing mostly fence lines, so its span density rose from
  the design's 65 to 82 even though the span count fell. The doc now trims repeated command and status names in prose
  and stays under 60 with no override, which the design's verification requires.
- Override caps carry headroom above today's measurement: 1200 lines for 1160, 500 for 478, and 760 for 736. The stale
  check only compares against the type budget, so this does not hide growth.
- The config key table's four type-budget rows say `per type` instead of `0` / `[]`, because the built-in tables now
  set values while a new type still starts off. The meaning column still explains that `0` and an empty list mean no
  cap.

## Open issues

### Task 10

- None.

### Task 11

- None.

### Task 12

- The concept template at `internal/templates/files/docs/concept.md` tells the writer to add a Mermaid diagram but
  contains no fence. A concept doc generated from it and linted before it is filled in gets a `diagram` finding. Left
  alone because the template is a comment-filled starter and this task did not name it.

## Next-phase notes

### Task 10

- The concept type has no `diagram_sections` yet, so the skill's reworded concept-diagram rule describes the defaults
  the next task sets, not current behavior. Task 11 must add `diagram_sections = ["Overview"]` on `concept` and an
  Overview diagram to every concept doc, including `living-docs`.
- The new section moved `living-docs` from 103 to 120 written lines and added eight code spans; it stays well under the
  planned 250-line and 60-span concept budgets.
- `docs index` was rerun; it made no change, because titles and summaries did not move.

### Task 11

- The next task sets the default budgets and `diagram_sections = ["Overview"]` on `concept`, then adds an Overview
  Mermaid diagram to all four concept docs. `change-lifecycle` now has no fences at all, so its Overview diagram will be
  the only one, as the design's "no fence but Mermaid" check expects.
- `docs/reference/change-files.md` is a reference doc, so the design's reference budget (600 lines, no span cap, any
  fence) applies. It is about 200 lines and needs no override.

### Task 12

- None; this is the last task. The final gate should still run `docs lint --all`, `docs generate --check`,
  `good-vibes check`, and `go test ./...` on the merged tree.
- Every override now names a reason a reviewer can check, and `change-lifecycle` has no override and no fence but
  Mermaid, matching the design's verification.

## Files touched

- `.agents/skills/docs/SKILL.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/living-docs.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/llms.txt`
- `docs/reference/change-files.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/cli/cli_test.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/templates/files/skills/docs/SKILL.md`
- `internal/templates/testdata/golden/skills/docs/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-10, task-11, task-12
- Verify: verify passed: lint 3.1s, test 47.7s, docs 1.3s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
