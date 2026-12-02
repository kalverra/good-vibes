# Task 10 handoff

## Done

- Ran `good-vibes docs area sync` on this repo. It moved all 129 ADRs into their area folders, sent the two replaced
  Herdr ADRs to `docs/decisions/herdr/replaced/`, and rewrote the relative links in the moved files.
- Ran `good-vibes docs index`; it regenerated `docs/llms.txt`, `docs/decisions/llms.txt`, and the nine area maps with
  the new paths.
- A second `docs area sync --dry-run` reports `would move 0`, so the migration is idempotent.
- `good-vibes check`, `good-vibes docs lint`, `good-vibes status`, `good-vibes docs for internal/change --git`, and
  `good-vibes pr-body commit-provenance` all succeed. The docs lookup and PR body show the nested ADR paths.
- Reflowed the three long lines that the longer links created in `changes/conventional-commits/proposal.md`, so the
  markdown check passes.

## Deviations

- None.

## Open issues

- `docs/guides/getting-started.md` still says a new ADR lands at `docs/decisions/rate-limit-api.md`. The guide is
  written for a repo without declared areas, but this repo now has them, so its example is stale. No task names it.
- `README.md` states the same flat path in its workflow summary and `done` example. It also describes the default
  fresh-repo layout, which has no areas, so it was left alone.
- Several ADRs mention old ADR paths in prose or code spans, for example `docs/decisions/herdr-app.md`. The design keeps
  path mentions as written, so those stay.
- Nine untracked area directories and the deleted root files are not yet staged; the next binary commit needs to pick
  them up as renames.

## Next-phase notes

- The migration is complete; the next docs task can change the **Area** and **ADR** glossary entries and the
  `docs/guides/reorganize-adr-areas.md` steps without describing a pending move.
- Consider whether the getting-started guide and README quickstart should show the area path, or stay flat because they
  describe a fresh repo that declares no areas.
- `docs area sync` is a safe repair command now: a hand-moved ADR is reported by `check` and moved back by a rerun.

## Commit

File ADRs under area folders

The resolver, movers, and lint rule were ready, but this repo still kept every ADR in one flat folder. Running the
migration makes the declared areas real, clears the pre-migration warnings, and gives the docs and PR lookups the
nested paths they now expect.
