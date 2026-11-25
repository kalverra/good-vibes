---
slug: doc-shape
run: 20261125-014411-doc-shape
outcome: done
generated: 2026-11-25T02:11:53Z
---

# Run summary: doc-shape

## Outcome

- Status: done
- Branch: doc-shape
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 2
- Checkpoints: 7
- Duration: 24m44s
- Cost: $0.66
- Fresh input tokens: 514209
- Cache read tokens: 5804116
- Cache write tokens: 100202
- Output tokens: 66386

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1109819 | $0.40 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 5375094 | $0.26 |

## Phases

### Phase 1: Move the flow's headings into one leaf

Tasks:

- [x] Add `internal/docshape` with the heading constants, the section lists, `Headings`, `IsStandardProposal`, and `IsLensReserved`. Move `change-record`'s heading constants and `ProposalSections`, `CloseoutSections`, and `check.DesignSections` into it, and repoint `change`, `check`, and `docs/lint.go` (Goals alias through `Headings`), with `docshape` unit tests
- [x] Replace `config.builtinSectionTitles` with `docshape.IsLensReserved` and replace `TestBuiltinLensTitlesCoverFlowSections` with the exact-15 table test, so `config_test` no longer imports `change` or `check`
- [x] Switch `orchestrate/summary.go`, `orchestrate/lane.go`, and `change/handoff.go` to the summary and handoff constants, drop `summaryDoneHeading`, and add the summary round-trip test

Phase totals: 3 checkpoints, 11m26s, $0.12, 3275613 input / 31736 output / 3055838 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/docshape` with the heading constants, the section lists, `Headings`, `IsStandardProposal`, and `IsLensReserved`. Move `change-record`'s heading constants and `ProposalSections`, `CloseoutSections`, and `check.DesignSections` into it, and repoint `change`, `check`, and `docs/lint.go` (Goals alias through `Headings`), with `docshape` unit tests

- Added `internal/docshape`, a standard-library-only leaf, with the flow's heading constants, `ProposalSections`,
  `DesignSections`, `CloseoutSections`, `Headings`, `IsStandardProposal`, and `IsLensReserved`.
- Moved `change`'s heading constants and its proposal/close-out section lists into the leaf and deleted
  `internal/change/sections.go`; `check.DesignSections` moved too.
- Repointed `change` (record, close-out, ADR renderer, provenance), `check`, and `docs/lint.go`; the Goals alias now
  comes from `docshape.Headings` in all three places.
- Added `docshape` unit tests for list contents and order, fresh copies, `Headings`, `IsStandardProposal`, and the exact
  15 lens-reserved titles (any case) with `Phases` and `Done` excluded.
- `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` pass.

### Task 2: Replace `config.builtinSectionTitles` with `docshape.IsLensReserved` and replace `TestBuiltinLensTitlesCoverFlowSections` with the exact-15 table test, so `config_test` no longer imports `change` or `check`

- Deleted `config.builtinSectionTitles`; `validateLenses` now rejects a title through `docshape.IsLensReserved`, so the
  hand-kept copy of the flow's headings is gone.
- Replaced `TestBuiltinLensTitlesCoverFlowSections` with `TestLensesRejectBuiltinSectionTitles`, a table of exactly the
  15 reserved names plus checks that `Phases` and `Done` still load.
- `config_test` now imports only `config`; it no longer needs `change`, `check`, or `docshape`.

### Task 3: Switch `orchestrate/summary.go`, `orchestrate/lane.go`, and `change/handoff.go` to the summary and handoff constants, drop `summaryDoneHeading`, and add the summary round-trip test

- `orchestrate/summary.go` writes `## Phases`, `#### Done`, and `## Docs checked` through `docshape`, reads the handoff's
  `Done` through the same constants, and no longer has `summaryDoneHeading`.
- `change/handoff.go` reads and writes the handoff `Done` heading through `docshape.HandoffDone`, and
  `orchestrate/lane.go` reads it the same way when deciding whether to keep an old worker handoff.
- `change/prbody.go` now matches the summary's level-four `Done` heading through `docshape.HandoffDone`, so the PR
  renderer and the summary writer share one name.
- Added `TestBuildSummaryRoundTripsThroughPRBody`: `BuildSummary` output goes through `change.ReadRecord` and
  `change.RenderPRBody`, which must yield each phase's heading and Done text.

### Phase 2: One hint rule, applied to ADRs

Tasks:

- [x] Add `StripHints` and `FitsInHint`. Move `lens`'s strip rule and `-->` guidance check onto them, and switch `Closeout.Sections` and the PR renderer from `change`'s `htmlComment` to `StripHints`, deleting both regexes, with the unclosed-comment tests
- [x] Strip hints from every proposal section `renderADR` copies, with a test that a lens guidance comment and a left proposal hint never reach the ADR. Update `docs/concepts/change-lifecycle.md` "Decisions" to say `done` drops hint comments from copied sections
- [x] Update ARCHITECTURE.md `### Storage and read models`: add the `docshape` box (flow headings and hint rule) with edges to config, docs, change, check, lens, and orchestrate

Phase totals: 4 checkpoints, 12m42s, $0.52, 2991557 input / 32023 output / 2628790 cache read / 100202 cache write tokens

Checkpoints: task-4, task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `StripHints` and `FitsInHint`. Move `lens`'s strip rule and `-->` guidance check onto them, and switch `Closeout.Sections` and the PR renderer from `change`'s `htmlComment` to `StripHints`, deleting both regexes, with the unclosed-comment tests

- Added `docshape.StripHints`, which drops every closed HTML comment and cuts at an unclosed `<!--`, and
  `docshape.FitsInHint`, which reports whether text holds `-->`.
- `lens` now builds its filled check on `strings.TrimSpace(docshape.StripHints(body))` and its guidance check on
  `docshape.FitsInHint`, so its own comment regex is gone.
- `Closeout.Sections` and the PR renderer (`extractOpeningParagraph` and `parseConsequences`) call
  `docshape.StripHints`; `change`'s shared `htmlComment` regex is gone.
- Added `TestStripHints` and `TestFitsInHint`, plus unclosed-hint tests for `Closeout.Sections` (the section is empty)
  and the PR renderer (text after the hint is cut).

### Task 5: Strip hints from every proposal section `renderADR` copies, with a test that a lens guidance comment and a left proposal hint never reach the ADR. Update `docs/concepts/change-lifecycle.md` "Decisions" to say `done` drops hint comments from copied sections

- `renderADR` passes every copied proposal section, standard and extra, through `docshape.StripHints`, so a lens
  guidance comment or a leftover proposal hint no longer reaches the ADR. Close-out bodies still arrive already
  stripped from `Closeout.Sections`.
- Added `TestDoneStripsHintsFromCopiedProposalSections`: a hint left in Context and a lens guidance comment above the
  prose both vanish, while the prose stays verbatim.
- Updated `docs/concepts/change-lifecycle.md` "Decisions" to say `done` drops HTML hint comments from every copied
  proposal section.

### Task 6: Update ARCHITECTURE.md `### Storage and read models`: add the `docshape` box (flow headings and hint rule) with edges to config, docs, change, check, lens, and orchestrate

- Added the `docshape` box to ARCHITECTURE.md's `### Storage and read models` diagram, labelled "flow headings and hint
  rule", with edges to config, docs, change, check, lens, and orchestrate.
- Split the combined `docs and change` node into separate `docs` and `change` nodes, both still fed by the frontmatter
  and markdown node, so `docshape` can point at each one.
- Added a sentence beside the diagram saying `docshape` names the flow's headings and one hint rule for those six
  packages.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/living-docs.md — still true: `lintSections` behavior is unchanged. The Goals alias now comes from `docshape.Headings`, and the doc does not describe the alias spelling. (claude@claude-sonnet-5-5)
- docs/concepts/orchestrated-runs.md — still true: summary headings and bytes are unchanged (golden files untouched), and the placeholder note and `## Docs checked` description still match what the writers and `done` use. (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: `check` findings and messages are byte-identical; only the source of the section lists moved. (claude@claude-sonnet-5-5)
- docs/reference/config.md — still true: a lens title must not reuse a built-in heading. The same 15 names are rejected, now through `docshape.IsLensReserved`. (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — still true: the decision type's required sections (Context, Goals and non-goals, Decision) and the alias rule are unchanged. (claude@claude-sonnet-5-5)
