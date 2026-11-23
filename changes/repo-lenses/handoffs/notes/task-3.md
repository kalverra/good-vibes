# Task 3 notes

## Done

- `check.LoadLenses` loads the configured lenses once per check run and turns a broken guidance file into one `lens`
  finding on `good-vibes.toml`; `check.All` and the single-change CLI path both use it.
- `check.Change` and `check.Changes` take the loaded lenses. A `proposed` change needs prose in every proposal-stage
  lens section, and an `accepted` or `designed` change needs it in every design-stage lens section.
- A missing section and a section holding only HTML comments are separate errors. A section with any prose, including
  `Not relevant: why`, passes. Later statuses are not checked.
- Tested each proposal and design status gate, comment-only and multi-line-comment sections, and the one-finding rule
  for a broken guidance file across two changes.
- Added the lens rule to `docs/concepts/change-lifecycle.md`.

## Deviations

None.

## Open issues

- The extra proposal-section copy into the ADR is the next task; close-out still keeps only `ProposalSections`.
- `check` reports a broken guidance file only when it runs. `design` confirming an existing design still succeeds, as
  the phase 1 notes said.

## Next-phase notes

- Phase 3 can reuse `lens.Load` once at run start; `LoadLenses` is check-specific because it owns the config finding,
  so `orchestrate` should call `lens.Load` directly and stop the run on error.
- Lens titles are unique enough for sections because config rejects built-in names; duplicate titles across lenses are
  still unchecked, so a repo that repeats one gets both findings on the same section.

## Commit

Require filled lens sections in check

A repo's lenses only hold when check reads them back, so a proposed change now needs prose in every proposal lens
section and an accepted or designed change needs it in every design lens. Status gates keep a new lens from failing
changes already past that stage, and a broken guidance file is one config finding rather than one per change.
