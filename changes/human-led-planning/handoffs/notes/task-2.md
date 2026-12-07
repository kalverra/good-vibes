# Task 2: Key decisions is a required design section

## Done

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

None. The design template already scaffolded the section in Task 1, so this task only made it required.

## Open issues

- `good-vibes docs lint` still reports three warnings that predate this change: a short summary in
  `docs/decisions/release/build-version.md`, a `hand-reference` warning on `docs/reference/change-files.md`, and the
  orchestration area over its ADR cap.

## Next-phase notes

- Any new design fixture must include `## Key decisions` before `## Context`. The CLI helper `fillEmptySections` fills it
  automatically after `design` scaffolds; hand-written fixtures need the prose added.
- The Key decisions labels in `internal/interview` are `Approach`, `Touches`, and `Done when`. Any prose in the section
  counts as filled, so the labels are a convention, not a grammar rule.
- A scaffolded design is now refused by `check` until Key decisions has prose, which is the intended Phase 2 behavior.

## Commit

feat: require a Key decisions design section

People settle the design's approach, blast radius, and proof before an agent plans the work, so the flow needs a
required place for those choices. Existing designs now carry theirs, and the checks name the section when it is empty.
