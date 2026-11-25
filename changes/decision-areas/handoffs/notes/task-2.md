# Task 2 notes

## Done

- Added proposal `area` and `replaces`, scaffolded by `propose --area` and `--replaces` and written by the proposal
  template.
- `check` now fails an active proposal with no declared area, an undeclared area, or a broken `replaces` entry (invalid
  slug, duplicate, itself, or no ADR in the decisions folder).
- Close copies `area` unchanged and `replaces` as `adr-<slug>` ids into the ADR, and adds a forceable `area` check when
  the repo declares areas and the proposal has none.
- Updated the proposal and close skills, ran `good-vibes update` to refresh `.agents/skills`, and documented the new
  proposal fields and the `propose` and close behavior.

## Deviations

None.

## Open issues

- This repo still declares no areas, so the close `area` check stays dormant until Phase 4.
- The proposal `replaces` check only proves an ADR exists. Doc lint still proves the target is a decision doc and is not
  the same doc.

## Next-phase notes

- `change.DoneOptions.Areas` and `change.CheckArea` are ready for the close path. `closing.checks` now includes `area`
  as a forceable check, so `ForcedSkips` order starts with `area`.
- `renderADR` sets `docs.Decision.Area` and `docs.Decision.Replaces`; map and read-surface phases can read them from the
  scan without another close change.
- `propose` still does not print the declared areas after scaffolding. The reorganizing flow's propose hint belongs to a
  later phase.

## Commit

Carry areas and replacements from proposal to ADR

The proposal is the only place a change records its area and the ADRs it supersedes, so the close must carry both into
the decision doc. The area check keeps orchestrated closes from writing unsorted ADRs once a repo declares areas.
