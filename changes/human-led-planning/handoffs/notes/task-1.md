# Task 1: Interview questions and human-first hints

## Done

- Added `internal/interview` with `ProposalQuestions`, `KeyDecisionQuestions`, `QuestionHints`, `Pending`, and `Fill`.
  `Fill` replaces whole sections, writes labeled paragraphs in shared sections, drops hints, and rewrites front matter
  picks through the normalizers.
- Added `change.NormalizeAmends` and `change.NormalizeDependsOn` and made `cli` call them, so `interview` shares the
  command's rules.
- Rendered the proposal hints and the design's Key decisions hint from the interview questions. The design template now
  scaffolds `## Key decisions`.
- Removed the Mermaid Before/After pair and the ratings rubric from the scaffold comments; both skills already carry
  that agent guidance.
- Updated the golden files, the stale `propose --help` wording, the generated commands reference, the change-lifecycle
  concept, and the change-files reference.

## Deviations

- `interview` imports `change`, `config`, `frontmatter`, and `markdown` in addition to `docshape` and `lens`. The
  front-matter picks need the existing normalizers, which live in `change` and `config`, and `Fill` needs the section and
  front matter helpers.
- The design template scaffolds `## Key decisions` in this task so its hint can render from `KeyDecisionQuestions`.
  `docshape.DesignSections`, the active-design backfill, the glossary term, and the full section docs remain Task 2.
- Added the `docshape.KeyDecisions` constant now, without adding it to `DesignSections`. Task 2 should not redeclare it.
- Moved `normalizeAmends` and `normalizeDependsOn` from `internal/cli` to exported functions in `internal/change` rather
  than copy them.

## Open issues

- A scaffolded design now has a Key decisions section that `check` and `design` do not validate until Task 2 adds
  `docshape.KeyDecisions` to `DesignSections`. A design scaffolded by this task still needs the Task 2 rule.
- `docshape.IsLensReserved` does not yet reserve `Key decisions`; adding it to `DesignSections` in Task 2 covers it.
- `Pending` intentionally skips front matter picks. Phase 2 must decide when to offer the area, amends, depends-on, and
  tickets pickers, since an empty optional key is not an unanswered text question.

## Next-phase notes

- Task 2: add `docshape.KeyDecisions` as the first entry in `DesignSections`, backfill this repo's active designs, and
  add the glossary term, the section docs, and the `interview` code-map entry. The design template already writes the
  section, and the constant already exists.
- `Fill` takes the whole document (front matter plus body), not just the body. `QuestionHints` returns a map keyed by
  section heading; `templates.Data.ProposalHints` and `DesignHints` carry it to the templates.
- `QuestionHints` joins every question in a shared section, so a section's hint stays in question order.

## Commit

feat(interview): ask plain questions in scaffolds

The proposal scaffold now asks the person in plain language instead of addressing an agent, and the same question text
feeds the guided flow that follows. Reusing the command normalizers keeps hand-written front matter picks identical to
the flag path.
