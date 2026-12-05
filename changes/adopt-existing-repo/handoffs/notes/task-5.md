# Task 5 note

## Done

- Added the embedded `gv-adopt` skill. It walks `gv-configure`, the starter high-level fill committed in one commit, `docs adopt --dry-run`, `docs adopt`, reviewing the guesses, `docs index`, `docs lint`, and `check`.
- Ended `gv-configure` with a pointer to `gv-adopt` for a repo that already has code or docs.
- Refreshed this repo's `.agents/skills/` copies through `good-vibes update`; `gv-adopt` was created and `gv-configure` gained the new pointer.
- Added an "Adopt an existing repo" section to the getting-started guide and listed `gv-adopt` in the agent-access skill list, the CLI reference prose, and the regenerated commands reference.
- Added template tests for the adopt flow and the configure pointer, and updated the init, skills-count, and managed-copy count assertions.

## Deviations

- Added `amends: [glossary]` to the accepted proposal. Tasks 1 and 4 edit `GLOSSARY.md` ("Starter doc", "Managed copy", and "Managed block"), but the proposal did not declare it, so `good-vibes check adopt-existing-repo` failed the high-level guard. The design expects that check to pass.
- There is no separate golden file for skills. The template-wide skill loops plus a new `TestAdoptSkillWalksAdoptionFlow` cover `gv-adopt`, so the design's "golden tests cover gv-adopt" is met without a new golden fixture.

## Open issues

- `README.md` still tells an existing repo to run `docs index` once docs carry front matter and does not name `gv-adopt`. Changing it needs a change that lists `readme` in `amends`; this change declares only `glossary`.
- ADRs under `docs/decisions/` still say "nine skills" where they describe the state at the time. They are history and were left alone.

## Next-phase notes

- The root-discovery task makes `good-vibes check` work from `changes/`, which is the directory the adopt flow creates. No skill text change is needed for that.
- If a later change updates `README.md`, reuse the same adopt order and add `readme` to its `amends` list.

## Commit

feat(skills): Add the gv-adopt skill

A repo with code and docs had no single path from choosing checks to giving its existing docs front matter. The new skill puts config, the starter high-level fill, docs adopt, and the first check in one order, and gv-configure now hands off to it.
