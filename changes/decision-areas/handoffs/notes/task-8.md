# Task 8: Run the areas skill on this repo

## Done

- Proposed nine areas with one-line summaries in a blocker and got a person's approval before writing. Declared them
  in `good-vibes.toml`: `runs`, `orchestration`, `review`, `docs`, `changes`, `agents`, `herdr`, `tui`, and `release`.
- Assigned all 119 ADRs with `good-vibes docs area set`; `docs area` reports no unsorted or undeclared ADRs.
- Set `replaces: [adr-herdr-app]` on `adr-agy-reviewer-permissions` and `replaces: [adr-herdr-board]` on
  `adr-live-run-view`, the two ADRs whose prose says it supersedes an earlier one.
- Added `area` to the eight open proposals: `docs` for `adr-front-matter`, `decision-areas`, and
  `review-and-security-docs`; `changes` for `design-accept`; `runs` for `land-batch` and `stacked-runs`; `review` for
  `review-prs` and `shared-check-slots`.
- Ran `good-vibes docs index`. The top map is 15 lines with one line per area, and each area has its own map under
  `docs/decisions/areas/`.

## Deviations

- The installed `good-vibes` on `PATH` predated this branch and failed on `area` in the proposal and on
  `docs.areas.*` in config. I refreshed it with `mise run install:local` (`fedf6b0-dirty`) before the final checks. The
  repo changes themselves match the approved plan.
- `README.md` was left alone because its decisions line does not name a flat list.

## Open issues

- `adr-herdr-app` and `adr-herdr-board` still carry their original prose. The map marks them replaced; nothing edits the
  old ADR, as the design requires.
- The proposal `area` key is hand-written here because no CLI command edits proposal front matter. Future proposals get
  it from `propose --area`.
- `docs/decisions/areas/` is generated output. Editing an area map by hand loses the next `docs index`.
- The binary must be at least as new as this repo, as the design's rollout order says. `~/go/bin/good-vibes` was
  refreshed here, but another machine reading this checkout with an older binary gets the strict front-matter error.

## Next-phase notes

- There is no task after this one in Phase 4. The close-out can cite the 15-line top map and the clean `docs area`
  report.
- `docs lint`, `good-vibes check`, `docs index`, `rumdl check .`, and the `docs`, `cli`, `change`, `closing`, and `check`
  package tests all pass on the final tree.
- Keep the `[docs.areas.*]` tables in `good-vibes.toml` in sync with the `area` values. `docs area` names any mismatch;
  `docs area rename` and `set` fix the ADRs, and config is edited by hand.

## Commit

Group ADRs into nine decision areas

The flat decisions map grew with every ADR and gave a reader no subject to scan. Nine declared areas split it into a
15-line top map plus one map per area, assign all 119 existing ADRs, and mark the two ADRs whose prose supersedes an
earlier one.
