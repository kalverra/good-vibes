# Phase 4: Phase 4: Generate first in every repo

## Done

### Task 6: Add `generated: true` front matter, the `generated-prose` rule, the budget skip, and the `Scan.Impact` skip. Docs: update `docs/reference/doc-front-matter.md` and the Generated regions section of `docs/concepts/living-docs.md`.

- `generated: true` is a front-matter field, parsed strictly like every other key.
- A generated doc gets a `generated-prose` finding when a non-blank line outside a generated region is not its H1; region
  markers and blank lines do not count.
- Generated docs skip `budget-lines`, `budget-spans`, `budget-fences`, and `budget-override` entirely.
- `Scan.Impact` keeps generated docs off the impact list; a doc with only some regions stays on it.
- `docs/reference/doc-front-matter.md` documents the field, a Whole-doc generation section, the rule, and the budget
  skip. The Generated regions section of `docs/concepts/living-docs.md` explains the flag and both skips.

### Task 7: Add `hand-list` beside `hand-table`. Add the `generate_first` doc-type key (on for `reference` in the embedded defaults), the `hand-reference` warning, and the `handwritten` reason with its no-longer-needed report. Give the `reference.md` starter a generated-region placeholder. Docs: add the key to `docs/reference/config.md` and the rules to `docs/reference/doc-front-matter.md`.

- `hand-list` flags a bullet list of three or more names from one vocabulary, sharing `hand-table`'s patterns and
  exclusions. Markdown gained `BulletLists`, and `Tables` and `BulletLists` now share one visible-line mask.
- `generate_first` is a doc-type key, `true` on `reference` in the embedded defaults. A doc of that type with no
  generated region and no `generated: true` gets a `hand-reference` warning at `warn` level, even when the doc changed.
- A `handwritten` front-matter reason clears `hand-reference`; a reason the doc no longer needs once it has a region is
  reported as `handwritten`.
- The `reference.md` starter carries a generated-region placeholder and a comment that names the generate-first rule.
- `docs/reference/config.md` has the generated `generate_first` key row, and `docs/reference/doc-front-matter.md`
  documents the field, the key, and the `hand-list`, `hand-reference`, and `handwritten` rules.

### Task 8: Teach the `docs` and `configure` skills generate-first with the native tool table, and have `configure` offer to wire a generator per hand-written reference doc. Add the reader test and the generate-first audit to the `docs-prune` skill. Run `good-vibes update`, then verify on throwaway copies of parlay-club and pr-triage. Docs: update the Pruning section of `docs/concepts/living-docs.md`.

- The `docs` skill teaches generate-first: it names `hand-reference`, `hand-table`, and `hand-list`, says to check the
  repo's own stack before writing a printer, and lists native tools by the fact they document.
- The `configure` skill offers a generator for each `hand-reference` finding, writes the `[docs.generated.<name>]`
  table and region markers, records a `handwritten` reason when no source exists, and validates with `docs generate` and
  `docs lint`.
- The `docs-prune` skill gains the reader test and the generate-first audit, and its finding list now names
  `hand-table`, `hand-list`, and `hand-reference`.
- The Pruning section of `docs/concepts/living-docs.md` names both audits and points at the `docs` skill for the native
  tools.
- Ran `good-vibes update` here and on throwaway copies of parlay-club and pr-triage. Their copies picked up the new
  skills, `check` warned `hand-reference` on their reference docs, and `guide docs-prune` named both audits and the
  native tool table.

## Deviations

### Task 6

- The design says only the H1 may sit outside a region. I also let blank lines and the region markers themselves pass,
  because a generated doc must carry markers and blank lines are not prose.
- `living-docs.md` was already at the edge of its 250 written-line budget after the Readers section and the docs-pass
  edits. I condensed the Generated regions prose to fit and dropped the sentence naming `tools/docgen` as a repo-only
  tool; the doc still names `tools/docgen` in the next paragraph.

### Task 7

- `hand-list` requires every item to be exactly one code span, mirroring `hand-table`'s every-cell rule, rather than
  counting a subset of three names in a larger list.
- `handwritten` is a plain string; a blank or whitespace-only reason counts as absent and leaves `hand-reference` in
  place.
- The starter's placeholder is a real region marker with no `docs.generated` table. `docs lint` passes as the design's
  verification asks, but `check` will ask the repo to register a generator before that placeholder region checks clean.
- The config reference had no room for the new prose under its line budget, so only the generated key row landed there;
  the rule explanation lives in `doc-front-matter.md`.

### Task 8

- `docs-prune` points at the native tool table in `good-vibes guide docs` instead of copying all six rows into a third
  skill. The guide output names the table and its fact categories, and keeping one copy avoids three texts drifting.
- The expanded Pruning section pushed `living-docs.md` six written lines over its concept budget, so it is one short
  paragraph that points at the skill for the full high-level guard list instead of repeating every step.

## Open issues

### Task 6

- This task only adds the flag and the checks. The `generated` package still compares region bodies, and no generator
  prints front matter, an H1, or an intro yet; Phases 5 and 6 wire that.
- A `generated: true` doc with no region at all and only an H1 passes `generated-prose`, as the design specifies. Nothing
  proves the flag is honest until a drift check compares at least one region.
- High-level docs still use their own `max_prose_lines`; the budget skip only reaches configured doc types. A generated
  high-level doc would need that path handled separately.

### Task 7

- This repo's `change-files`, `doc-front-matter`, and `run-state` references now warn `hand-reference`; Phases 5 and 6
  wire their generators.
- `docs template reference` output has an unregistered region until its user adds a `docs.generated.<name>` table, so
  `check` fails until then even though lint passes.
- `hand-list` groups adjacent bullet lines only. A loose list with blank lines between items becomes several short
  lists, so three names split that way do not trigger.

### Task 8

- The native tool table lives in both the `docs` and `configure` skills. They must be edited together until something
  shares a single source.
- parlay-club's throwaway check still exits 1 on a pre-existing `area` error in `changes/live-api-watch/proposal.md`; the
  baseline clone has the same error, so this change adds no failure. Its warnings drop by one after `update` (179 to
  178), and the seven `hand-reference` warnings are unchanged.
- The `reference.md` starter still leaves an unregistered `reference` region until its repo adds a `docs.generated` table
  or a generator; Task 7 notes that gap and `configure` is now the place that closes it.

## Next-phase notes

### Task 6

- Task 7 can set `generated: true` on the docs it fully generates. Lint accepts the H1 outside a region or inside one,
  and the region markers still need `docs.generated` tables.
- Keep `hand-list`, `generate_first`, `hand-reference`, and `handwritten` in Task 7; none of them are in this change.
- A generated doc keeps every other body rule: `names-path`, `hand-table`, `fence-marker`, and the fence checks still
  run, while fences and code spans inside regions are already skipped by the markdown helpers.

### Task 7

- Phase 5 and 6 generators should set `generated: true` and register `docs.generated` tables. The starter's placeholder
  region is named `reference`.
- Task 8's `configure` work can offer a generator for each `hand-reference` finding and explain `handwritten` for docs
  with no source of truth.
- `hand-table` and `hand-list` share `namesVocab`; reuse it if another list shape needs the same vocabulary test.

### Task 8

- Phase 5 and 6 can rely on `configure` to offer the `docs.generated` table for this repo's remaining hand-written
  references, though this repo already has `tools/docgen` for the printers.
- Phase 4 is now complete; Phase 5 starts with moving the commands reference into `Long` help and replacing its regions.
- If the duplicated native tool table becomes a maintenance problem, a shared template partial is the smallest fix.

## Files touched

- `.agents/skills/gv-configure/SKILL.md`
- `.agents/skills/gv-docs-prune/SKILL.md`
- `.agents/skills/gv-docs/SKILL.md`
- `docs/concepts/living-docs.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/coverage.go`
- `internal/docs/coverage_test.go`
- `internal/docs/doc.go`
- `internal/docs/docs_test.go`
- `internal/docs/handlist.go`
- `internal/docs/handtable.go`
- `internal/docs/lint.go`
- `internal/markdown/lists.go`
- `internal/markdown/lists_test.go`
- `internal/markdown/markdown.go`
- `internal/markdown/tables.go`
- `internal/markdown/visible.go`
- `internal/templates/files/docs/reference.md`
- `internal/templates/files/skills/configure/SKILL.md`
- `internal/templates/files/skills/docs-prune/SKILL.md`
- `internal/templates/files/skills/docs/SKILL.md`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, task-8
- Verify: verify passed: gv-fix 700ms, markdown 0s, docs 200ms; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
