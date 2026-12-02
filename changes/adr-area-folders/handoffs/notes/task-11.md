# Task 11 notes

## Done

- Added `amends: [glossary]` to the proposal front matter so the glossary edit is allowed under the guard.
- **ADR** now says it lives in its area's folder under `docs/decisions/`, or in `unsorted/` when it has no declared
  area.
- **Area** drops "a field, not a folder" and says `docs area set`, `rename`, and `sync` file each ADR under its area
  folder.
- Guide step 5 now says `set` and `rename` move each ADR into its area folder and fix relative links, not that they
  rewrite only the `area` line.

## Deviations

- The guide's **Agent flow** paragraph repeated the same stale "touches only the `area` and `replaces` front matter
  lines" claim. It was corrected in place, because no later task names it and it would otherwise contradict step 5.

## Open issues

- `.agents/skills/gv-areas/SKILL.md` and its source `internal/templates/files/skills/areas/SKILL.md` still say both
  commands "rewrite only the `area` line" and "Touch only the `area` and `replaces` front matter lines". No task names
  the skill, so it was left alone; `agents install` would ship the stale advice.

## Next-phase notes

- The glossary and guide now describe the folder layout, so the docs side of the change is consistent.
- `docs/guides/getting-started.md`, `README.md`, and the areas skill still show flat ADR paths where an area repo now
  uses folders. Each is outside this task.

## Commit

Amend glossary and area guide for folder layout

The glossary still called an area a field rather than a folder, and the
guide said `set` and `rename` only rewrote the `area` line. Both now
describe the ADR moves those commands perform.
