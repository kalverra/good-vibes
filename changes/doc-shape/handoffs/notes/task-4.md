# Task 4 handoff

## Done

- Added `docshape.StripHints`, which drops every closed HTML comment and cuts at an unclosed `<!--`, and
  `docshape.FitsInHint`, which reports whether text holds `-->`.
- `lens` now builds its filled check on `strings.TrimSpace(docshape.StripHints(body))` and its guidance check on
  `docshape.FitsInHint`, so its own comment regex is gone.
- `Closeout.Sections` and the PR renderer (`extractOpeningParagraph` and `parseConsequences`) call
  `docshape.StripHints`; `change`'s shared `htmlComment` regex is gone.
- Added `TestStripHints` and `TestFitsInHint`, plus unclosed-hint tests for `Closeout.Sections` (the section is empty)
  and the PR renderer (text after the hint is cut).

## Deviations

- None.

## Open issues

- `renderADR` still copies proposal sections without stripping hints. Task 5 owns that fix and the
  change-lifecycle doc update.

## Next-phase notes

- The only HTML comment regex left is `docshape.htmlComment`, so `renderADR` has one rule to call in Task 5.
- The unclosed-hint behavior is now pinned in three places: the leaf unit test, the close-out empty check, and the PR
  body cut.

## Commit

Share one hint rule across lens and change

The lens filled check and the change renderers each carried their own HTML
comment regex, so an unclosed hint could count as content in one place and not
another. Both now use the leaf's rule, and tests pin the close-out and PR
renderer behavior at the unclosed edge.
