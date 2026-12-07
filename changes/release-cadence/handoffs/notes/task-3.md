# Task 3 notes

## Done

- `release.yml` now accepts `workflow_call` with a required `tag` input. Checkout, the notes step, and
  `GORELEASER_CURRENT_TAG` all read that input, so a called run publishes the tag the caller pushed instead of `main`,
  while a person pushing a `v*` tag still starts the same workflow through `push: tags`.
- Added `.github/workflows/cut-release.yml` with the weekly Tuesday 14:00 UTC schedule, `bump` (`patch`/`minor`) and
  `dry_run` dispatch inputs, `release` concurrency, and `contents: write` plus `actions: read`.
- The `tag` job checks out `main` with full history, runs `go run ./tools/nexttag --bump`, then gates on the latest
  `test.yml`, `lint.yml`, and `release-check.yml` run for the exact SHA. A non-green commit makes a schedule skip with a
  job summary and try again next week, and makes a dispatch fail loudly.
- A `patch` cut (scheduled or dispatched) refuses to run when `good-vibes release notes` prints a Breaking changes
  section, telling the person to dispatch `minor`. On success the job pushes an annotated tag with `GITHUB_TOKEN`.
- The `release` job calls `release.yml` with `secrets: inherit` only when a tag was pushed, so `dry_run` and the
  "nothing to release" path skip publishing.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The release runbook rewrite should say that `cut-release.yml` always checks out `main`, even when a person dispatches
  from another branch, so a dispatch cannot tag an unmerged commit.
- The runbook should note that a pending CI run blocks a cut (dispatch fails, schedule waits a week) and that tag
  rulesets must allow GitHub Actions to push, otherwise the `tag` job fails.
- The CI gate asks `gh run list --limit 1`, relying on its newest-first ordering. If the repo starts re-running CI on
  the same commit, confirm the newest run is still the one that should decide the gate.
- The `release` job depends on `release.yml` remaining callable from the same ref; `uses: ./.github/workflows/release.yml`
  resolves the file at the caller's ref, which is `main` here.

## Commit

ci(release): add scheduled and manual release cuts

A tag pushed with GITHUB_TOKEN does not start other workflows, so the cut calls release.yml directly through a required
tag input. That keeps the ADR notes step as the one release path instead of copying its steps into a second workflow.
