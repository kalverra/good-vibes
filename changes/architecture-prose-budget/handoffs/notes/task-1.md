# Task 1 note: count visible prose per heading

## Done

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

## Deviations

- The design's final `prose` description names `max_prose_words`, but that key lands in Task 2. Task 1's description
  covers only the per-heading `max_prose_lines` behavior; Task 2 appends the word-cap clause.
- The task did not name `config.HighLevelDoc.MaxProseLines`'s doc comment, but it described the replaced count. I
  reworded it to match the new behavior so Task 2's `MaxProseWords` comment can mirror it.
- `rumdl` failed on two relative links in `changes/architecture-prose-budget/proposal.md` to
  `../trim-high-level-docs/proposal.md` and `../glossary-unused-terms/proposal.md`. Those sibling changes are
  uncommitted in the project checkout, so the run worktree does not have them, and the markdown gate failed before any
  code check ran. I changed both links to plain code spans with the same names. The prose and meaning are unchanged; a
  person can restore links once the sibling changes exist on the base branch.

## Open issues

- `good-vibes fix --fast` skips generation, so Task 2 must run `good-vibes docs generate` (or a non-fast fix) after
  changing `defaults.toml` or `docgen.go`; otherwise the generated references stay stale.
- This repo's `ARCHITECTURE.md` passes the new per-heading count at the configured 25 lines. The 12-line and 700-word
  defaults are Phase 2, and the trim change depends on this one.
- The proposal link edit is outside the task's file list. Revert it if the links are preferred and the gate can see the
  sibling change folders.

## Next-phase notes

- Task 2 can sum `ProseSection.Words` from one `ProseSections` call for the whole-doc cap; the field is already
  populated and table-tested.
- Append the `max_prose_words` clause to the `prose` entry in `internal/docs/rules.go` and to the high-level text in
  `internal/docs/docgen.go`, then regenerate the front-matter reference.

## Commit

docs(lint): count prose per heading

The prose rule counted every non-blank line in a whole `##` section, so
subsection headings and HTML comments spent a writer's budget. Splitting at
every heading and reusing the visible-text filter makes the cap measure prose
and clears the way for a whole-doc word cap.
