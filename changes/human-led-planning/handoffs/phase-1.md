# Phase 1: Phase 1: Human-first templates and the Key decisions section

## Done

### Task 1: Add the `interview` package with the proposal and Key decisions question tables…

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

### Task 2: Add `docshape.KeyDecisions` as the first entry in `DesignSections`, and scaffold it in…

- Added `docshape.KeyDecisions` as the first entry in `DesignSections`, so `check` reports a missing or comment-only Key
  decisions section, `design` and `implement` refuse to advance past it, and `IsLensReserved` keeps a lens from taking
  the heading.
- Filled a Key decisions section in every active design: `converge-phase-reviews`, `first-change-tutorial`,
  `human-led-planning`, `release-cadence`, and `trial-mode`. Each one states the chosen approach, what it touches, and
  how we will know it works.
- Added the `Key decisions` glossary term, documented the section in the change-lifecycle concept and the change-files
  reference, and added `interview` to the architecture code map.
- Updated the docshape, change, check, and CLI tests and fixtures for the new required section.

## Deviations

### Task 1

- `interview` imports `change`, `config`, `frontmatter`, and `markdown` in addition to `docshape` and `lens`. The
  front-matter picks need the existing normalizers, which live in `change` and `config`, and `Fill` needs the section and
  front matter helpers.
- The design template scaffolds `## Key decisions` in this task so its hint can render from `KeyDecisionQuestions`.
  `docshape.DesignSections`, the active-design backfill, the glossary term, and the full section docs remain Task 2.
- Added the `docshape.KeyDecisions` constant now, without adding it to `DesignSections`. Task 2 should not redeclare it.
- Moved `normalizeAmends` and `normalizeDependsOn` from `internal/cli` to exported functions in `internal/change` rather
  than copy them.

### Task 2

None. The design template already scaffolded the section in Task 1, so this task only made it required.

## Open issues

### Task 1

- A scaffolded design now has a Key decisions section that `check` and `design` do not validate until Task 2 adds
  `docshape.KeyDecisions` to `DesignSections`. A design scaffolded by this task still needs the Task 2 rule.
- `docshape.IsLensReserved` does not yet reserve `Key decisions`; adding it to `DesignSections` in Task 2 covers it.
- `Pending` intentionally skips front matter picks. Phase 2 must decide when to offer the area, amends, depends-on, and
  tickets pickers, since an empty optional key is not an unanswered text question.

### Task 2

- `good-vibes docs lint` still reports three warnings that predate this change: a short summary in
  `docs/decisions/release/build-version.md`, a `hand-reference` warning on `docs/reference/change-files.md`, and the
  orchestration area over its ADR cap.

## Next-phase notes

### Task 1

- Task 2: add `docshape.KeyDecisions` as the first entry in `DesignSections`, backfill this repo's active designs, and
  add the glossary term, the section docs, and the `interview` code-map entry. The design template already writes the
  section, and the constant already exists.
- `Fill` takes the whole document (front matter plus body), not just the body. `QuestionHints` returns a map keyed by
  section heading; `templates.Data.ProposalHints` and `DesignHints` carry it to the templates.
- `QuestionHints` joins every question in a shared section, so a section's hint stays in question order.

### Task 2

- Any new design fixture must include `## Key decisions` before `## Context`. The CLI helper `fillEmptySections` fills it
  automatically after `design` scaffolds; hand-written fixtures need the prose added.
- The Key decisions labels in `internal/interview` are `Approach`, `Touches`, and `Done when`. Any prose in the section
  counts as filled, so the labels are a convention, not a grammar rule.
- A scaffolded design is now refused by `check` until Key decisions has prose, which is the intended Phase 2 behavior.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `changes/converge-phase-reviews/design.md`
- `changes/first-change-tutorial/design.md`
- `changes/release-cadence/design.md`
- `changes/trial-mode/design.md`
- `docs/concepts/change-lifecycle.md`
- `docs/decisions/herdr/herdr-dynamic-agent-panes.md`
- `docs/decisions/review/default-review-standards.md`
- `docs/decisions/review/run-slow-checks-once.md`
- `docs/reference/change-files.md`
- `docs/reference/commands.md`
- `internal/change/normalize.go`
- `internal/change/unfilled_test.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/noinit_test.go`
- `internal/docshape/docshape.go`
- `internal/docshape/docshape_test.go`
- `internal/interview/interview.go`
- `internal/interview/interview_test.go`
- `internal/templates/files/design.md`
- `internal/templates/files/proposal.md`
- `internal/templates/templates.go`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/design-lenses.golden.md`
- `internal/templates/testdata/design.golden.md`
- `internal/templates/testdata/proposal-lenses.golden.md`
- `internal/templates/testdata/proposal.golden.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 300ms, lint 1.6s, markdown 100ms, test 45s, test-runs 1m50.9s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
