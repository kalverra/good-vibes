# Phase 2: Phase 2: Cut releases on a schedule and by hand

## Done

### Task 2: Add `tools/nexttag` with table tests over temp git repos, printing the next `v*` tag…

- Added `tools/nexttag`, a repo-only Go command that lists `v*` tags merged into `HEAD`, picks the highest release tag,
  counts commits since it, and prints the next tag for `--bump patch|minor`.
- It prints nothing and exits 0 when `HEAD` is already at the latest release tag, prints `v0.1.0` when no release tag
  exists, and refuses a `major` bump.
- Prerelease, shorthand, malformed, and build-metadata tags are ignored; tags on unmerged branches do not count.
- Added table tests over temp git repositories covering first release, tagged `HEAD`, patch and minor bumps, ignored
  tags, an unmerged branch tag, the major refusal, and the CLI's output.

### Task 3: Add `workflow_call` with a `tag` input to `release.yml`, and add…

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

### Task 4: Docs: rewrite `docs/runbooks/release.md` around the scheduled and dispatched cut, add…

- Rewrote `docs/runbooks/release.md` around the weekly schedule and the `cut-release.yml` dispatch, with `bump` and
  `dry_run`, and kept the `v*` tag push as a fallback that skips the automated gates.
- Documented the CI gate, the "nothing to release" exit, the always-`main` checkout, the `GITHUB_TOKEN` tag that cannot
  start `release.yml` through `push: tags` and the `workflow_call` handoff, and the ruleset bypass the tag job needs.
- Added a **Breaking changes** section: the proposal `breaking` note, a hand-dispatched `minor` instead of a scheduled
  patch, a migration through `good-vibes update` or manual steps in the note, and a raised `min_version`.
- Added a **Check for a stalled schedule** section with the 60-day disable and the pending-CI skip, plus the commands to
  check and recover, and noted in Rollback that a cut tags `main`.
- Added the breaking-change rule to `AGENTS.md` outside the managed block and regenerated `docs/llms.txt` for the new
  runbook summary.

### Phase review fix

- `cut-release.yml` now skips the breaking-change refusal when no `v*` tag is merged into `HEAD`, so the first cut is
  not blocked by the many existing `breaking` ADRs, and it says so in the job summary.
- `release.yml` passes the release tag to the notes step through `RELEASE_TAG` in `env:` and reads `"$RELEASE_TAG"`, so a
  pushed tag name cannot inject shell syntax.
- Added a `TestRun` case for `--bump major` that asserts the CLI errors and prints nothing.
- Noted the first-release exemption in the runbook's Breaking changes section.

## Deviations

### Task 2

- `golang.org/x/mod/semver` accepts shorthand tags such as `v1.2` as valid semver, which would make a patch cut from
  `v1.2` look like a release tag. The tool requires a full `vX.Y.Z` tag with no prerelease or build metadata, which also
  keeps tags like `v0.5.0+build.7` from becoming the release base.

## Open issues

### Task 4

- `good-vibes check release-cadence` reports pre-existing drift in `docs/reference/commands.md` (a missing `s`
  keybinding row). This change leaves it alone, and the configured gate's `docs lint` passes.

## Next-phase notes

### Task 2

- `cut-release.yml` can call the tool as `go run ./tools/nexttag --bump "$bump"`, and should treat empty output as
  "nothing to release" and exit 0.
- The tool deliberately has no `--dir` flag; it reads the repository in the current working directory, so run it from
  the checkout root.

### Task 3

- The release runbook rewrite should say that `cut-release.yml` always checks out `main`, even when a person dispatches
  from another branch, so a dispatch cannot tag an unmerged commit.
- The runbook should note that a pending CI run blocks a cut (dispatch fails, schedule waits a week) and that tag
  rulesets must allow GitHub Actions to push, otherwise the `tag` job fails.
- The CI gate asks `gh run list --limit 1`, relying on its newest-first ordering. If the repo starts re-running CI on
  the same commit, confirm the newest run is still the one that should decide the gate.
- The `release` job depends on `release.yml` remaining callable from the same ref; `uses: ./.github/workflows/release.yml`
  resolves the file at the caller's ref, which is `main` here.

### Task 4

- The Breaking changes bullet says to raise `min_version` "once `init` writes it". Phase 3 should drop that qualifier
  once `init` writes the key, so the runbook reads as a standing rule.
- The runbook examples use `v0.4.0`. That is a placeholder; no release tag exists yet, so the first real cut prints
  `v0.1.0`.
- Phase 4's install guide should point at the same upgrade-then-`good-vibes update` sequence the notice and this
  runbook use.

### Phase review fix

- The breaking-change skip keys off any `v*` tag merged into `HEAD`, the same filter `nexttag` uses, so the first cut and
  a cut with only malformed tags both skip the check. The first tag is always `v0.1.0`, so that is safe.

## Files touched

- `.github/workflows/cut-release.yml`
- `.github/workflows/release.yml`
- `AGENTS.md`
- `docs/llms.txt`
- `docs/runbooks/release.md`
- `tools/nexttag/main.go`
- `tools/nexttag/main_test.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3, task-4, phase-2-review-2
- Verify: verify passed: gv-fix 300ms, lint 1.7s, markdown 100ms, test 5.9s, tidy 0s, actionlint 200ms, docs 300ms; skipped: test-runs (no matching files), mod (no matching files)
- Rounds used: 2 of 3; verify failures: 0
