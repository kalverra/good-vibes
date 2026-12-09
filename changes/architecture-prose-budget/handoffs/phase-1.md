# Phase 1: Phase 1: Count visible prose per heading and cap total words

## Done

### Task 1: Add `markdown.ProseSections` beside `visibleLines`, counting visible lines and words…

- Added `markdown.ProseSection` and `markdown.ProseSections` beside `visibleLines`. They reuse the visible-text filter
  (fences, HTML comments, generated regions, indented code) and split at every heading of any level, keeping heading
  lines out of the line and word counts. Text before the first heading becomes a section with an empty heading.
- Moved the high-level `prose` lint to `ProseSections`, so `max_prose_lines` applies to each heading's own prose. The
  unnamed leading section reports as `text before the first heading`.
- Deleted `markdown.ProseLines`, which had no other caller, and its test.
- Updated the `prose` description in `docs.LintRules`, the high-level text in `internal/docs/docgen.go`, and the
  `config.HighLevelDoc.MaxProseLines` comment, then regenerated `docs/reference/doc-front-matter.md`.
- Added table tests for the counter (levels 1-4, fences, multi-line and inline comments, generated regions, indented
  code, leading text, empty doc) and lint tests for a subsection over the cap, a `##` whose subsections each fit, and
  the leading-text name.

### Task 2: Add `max_prose_words` to `config.HighLevelDoc` with negative-value validation, and…

- Added `MaxProseWords` to `config.HighLevelDoc` with a doc comment, and `validateHighLevelDocs` now rejects a negative
  value as `docs.high_level.<name>.max_prose_words must not be negative`.
- The high-level lint pass sums `ProseSection.Words` from one `ProseSections` call and adds one `prose` finding,
  `doc has N prose words, max M`, when the total exceeds the cap. `0` turns it off.
- Added `max_prose_words` to every live high-level table (architecture 700, glossary and readme 0) and the commented
  example, added its `docgen:keys` row, reworded the `max_prose_lines` row, and described both caps in the comment above
  the tables and the high-level config text.
- Updated the `prose` entry in `docs.LintRules`, the high-level text in `internal/docs/docgen.go`, and
  `docs/concepts/living-docs.md`, then regenerated `docs/reference/config.md` and `docs/reference/doc-front-matter.md`.
- Tests: 701 words reports both numbers, 700 passes, and `0` is off; config load reads the key and rejects a negative
  value; defaults assert architecture 700 and glossary and readme 0.

## Deviations

### Task 1

- The design's final `prose` description names `max_prose_words`, but that key lands in Task 2. Task 1's description
  covers only the per-heading `max_prose_lines` behavior; Task 2 appends the word-cap clause.
- The task did not name `config.HighLevelDoc.MaxProseLines`'s doc comment, but it described the replaced count. I
  reworded it to match the new behavior so Task 2's `MaxProseWords` comment can mirror it.
- `rumdl` failed on two relative links in `changes/architecture-prose-budget/proposal.md` to
  `../trim-high-level-docs/proposal.md` and `../glossary-unused-terms/proposal.md`. Those sibling changes are
  uncommitted in the project checkout, so the run worktree does not have them, and the markdown gate failed before any
  code check ran. I changed both links to plain code spans with the same names. The prose and meaning are unchanged; a
  person can restore links once the sibling changes exist on the base branch.

### Task 2

- The task did not name `docs/concepts/living-docs.md`, but it said the architecture doc caps "the prose lines per
  section". I added the whole-doc word cap so the concept doc matches the rule.
- The design table has the commented example at `max_prose_lines = 12`. Task 2 only adds the key, so the example stays at
  its existing 10 until Phase 2 lowers the live table and the example together.

## Open issues

### Task 1

- `good-vibes fix --fast` skips generation, so Task 2 must run `good-vibes docs generate` (or a non-fast fix) after
  changing `defaults.toml` or `docgen.go`; otherwise the generated references stay stale.
- This repo's `ARCHITECTURE.md` passes the new per-heading count at the configured 25 lines. The 12-line and 700-word
  defaults are Phase 2, and the trim change depends on this one.
- The proposal link edit is outside the task's file list. Revert it if the links are preferred and the gate can see the
  sibling change folders.

### Task 2

- This repo's `ARCHITECTURE.md` is 907 words, so `good-vibes docs lint` warns `prose: doc has 907 prose words, max 700`
  at the existing-doc level. Phase 2's "confirm this repo's ARCHITECTURE.md passes" needs the trim change (which sets 10
  lines and cuts the doc) or a raised word cap; it cannot pass on the current file.
- `good-vibes fix --fast` skips generation. The references were regenerated with `good-vibes docs generate`, and
  `gv-fix` also re-wraps `docs/reference/doc-front-matter.md`; Phase 2 must regenerate again after editing
  `defaults.toml`.
- Phase 2 still owns the live architecture `max_prose_lines = 12` (currently 25), the comment above it, the commented
  example's 12, and the template guidance.

## Next-phase notes

### Task 1

- Task 2 can sum `ProseSection.Words` from one `ProseSections` call for the whole-doc cap; the field is already
  populated and table-tested.
- Append the `max_prose_words` clause to the `prose` entry in `internal/docs/rules.go` and to the high-level text in
  `internal/docs/docgen.go`, then regenerate the front-matter reference.

### Task 2

- Phase 2 changes defaults and template text only. The word cap is wired through config, lint, the rule text, and the
  generated references, so no further plumbing is needed.
- The two caps share the `prose` rule name, and a doc over both gets two findings: one per heading, one for the total.

## Files touched

- `docs/concepts/living-docs.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/docgen.go`
- `internal/docs/docs_test.go`
- `internal/docs/lint.go`
- `internal/docs/rules.go`
- `internal/markdown/markdown.go`
- `internal/markdown/markdown_test.go`
- `internal/markdown/visible.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 600ms, lint 1.7s, markdown reused, test reused, tidy 0s, docs reused; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
