# Phase 2: Phase 2: One hint rule, applied to ADRs

## Done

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

## Deviations

### Task 4

- None.

### Task 5

- None.

### Task 6

- None.

## Open issues

### Task 4

- `renderADR` still copies proposal sections without stripping hints. Task 5 owns that fix and the
  change-lifecycle doc update.

### Task 5

- None.

### Task 6

- None.

## Next-phase notes

### Task 4

- The only HTML comment regex left is `docshape.htmlComment`, so `renderADR` has one rule to call in Task 5.
- The unclosed-hint behavior is now pinned in three places: the leaf unit test, the close-out empty check, and the PR
  body cut.

### Task 5

- The heading is kept even when stripping leaves a copied proposal section empty, matching the existing empty-section
  behavior.
- An unclosed hint in a copied proposal section is cut at `<!--`, as everywhere else; the test pins the closed-comment
  case, and the leaf and other callers pin the unclosed one.

### Task 6

- None. This is the last task in the change.

## Files touched

- `ARCHITECTURE.md`
- `docs/concepts/change-lifecycle.md`
- `internal/change/closeout.go`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/change/prbody.go`
- `internal/change/prbody_test.go`
- `internal/docshape/docshape.go`
- `internal/docshape/docshape_test.go`
- `internal/lens/lens.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: no checks ran; skipped: lint (no matching files), test (no matching files), mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
