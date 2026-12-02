# Task 4

## Done

- `Decisions.Place(slug, area, replaced)` keeps the flat `Root/slug.md` layout when no areas are declared, and otherwise
  returns `Root/<area>/slug.md`, `Root/<area>/replaced/slug.md`, or `Root/unsorted/[replaced/]slug.md` for an empty or
  undeclared area.
- `config.validateAreas` rejects `areas`, `replaced`, and `unsorted` as area names with a reserved-name error.
- `closing.Prepare` loads the proposal and writes the new ADR at `Place(slug, proposal.Meta.Area, false)`.
- `recordPaths` predicts an active change's ADR from the proposal's area, and `snapshotRunMetadata` predicts from
  `proposal.Meta.Area`.
- Tests cover the `Place` layout table, the three reserved names, close into an area folder and into `unsorted`, the
  record's predicted path, and the run snapshot.

## Deviations

- The design does not say where the area for `recordPaths`' predicted path comes from. It reads the proposal's front
  matter and falls back to an empty area when the proposal cannot be parsed, because a record only reads a proposal's
  body and body-only fixtures are valid today.

## Open issues

- `Place` ignores `replaced` in a flat repo, as the layout section says. Close still passes `false`, so no ADR moves
  into a `replaced/` folder until phase 3.
- This task writes new ADRs in area folders but does not move the existing flat ones. Until the next task's `docs area
  sync` runs, a repo with areas can hold ADRs both at the root and in area folders; `Find` still resolves both.
- `pr-body` for an active change predicts the proposal's area folder. A closed change resolves its actual path, so the
  prediction only matters before close or when a change folder lingers without its ADR.

## Next-phase notes

- `Scan.PlanMoves` should use the same `Place` logic, including mapping an empty or undeclared area to `unsorted`.
- Anything that builds a `docs.Decisions` without `DecisionsFor`, such as a trial-mode redirect, must carry the declared
  `Areas` as well as `Root`, or `Place` silently returns the flat layout.
- The `adr-folder` lint rule can compare `doc.Rel` with `Place(slug, area, replaced)` once it has `Scan.ReplacedBy`.
- Config now rejects the three reserved names, so the docs task in this phase can document them as settled.
- Tests that count ADRs by globbing `docs/decisions/*.md` will miss area folders. Prefer `Scan.ADRs()` or a recursive
  walk.

## Commit

File ADRs in area folders on close

Close now writes the ADR under its declared area, with unsorted as the fallback, so the folder matches the area field.
Config reserves the folder names the layout uses so an area cannot collide with the map, replaced, or unsorted folders.
