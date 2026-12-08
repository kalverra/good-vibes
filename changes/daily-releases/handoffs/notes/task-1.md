# Task 1: daily schedule and auto bump in cut-release.yml

## Done

- Changed `cut-release.yml` to run daily at 14:00 UTC (`0 14 * * *`).
- Added `auto` as the `workflow_dispatch` bump option and default, keeping `patch` and `minor` as explicit overrides.
- Added a `Resolve bump` step that maps the requested mode to `patch` or `minor`: `auto` takes `minor` when
  `good-vibes release notes --to HEAD` contains `## Breaking changes`, an explicit `patch` fails on the same range, and
  both skip the notes before the first `v*` tag.
- Fed the resolved bump to `tools/nexttag` and kept the existing no-op exit for a `HEAD` that already carries the tag.
- Changed the scheduled CI-gate skip summary to `"Skipped today."` and removed the old `Refuse a breaking patch` step,
  whose guard now lives in `Resolve bump`.

## Deviations

- Quoted `resolved="patch"` because shellcheck (through `actionlint`) reads a bare `patch` as a command reference
  (SC2209), since `patch` is also an executable.

## Open issues

- `tools/nexttag` still refuses `major`, so a breaking change caps at a `minor` bump, as before.

## Next-phase notes

- Task 2 updates `docs/runbooks/release.md` and `AGENTS.md`; the runbook still describes the weekly patch schedule and
  the removed `Refuse a breaking patch` step.

## Commit

feat(release): cut daily and compute the bump from release notes

The release schedule now runs every day and lets the notes decide between a
patch and a minor. A breaking change in range bumps the cut automatically, while
an explicit patch still fails rather than mislabel it.
