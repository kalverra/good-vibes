---
slug: release-cadence
run: 20261207-213010-release-cadence
outcome: done
generated: 2026-12-07T22:43:11Z
---

# Run summary: release-cadence

## Outcome

- Status: done
- Branch: release-cadence
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 14
- Duration: 1h2m
- Cost: $4.36
- Fresh input tokens: 1115346
- Cache read tokens: 37518667
- Cache write tokens: 555997
- Output tokens: 277249

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 8367945 | $3.58 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 31099314 | $0.78 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 23m0s | 37% |
| Worker commands | 10m22s | 16% |
| Worker other | 8m54s | 14% |
| Gate checks | 11m18s | 18% |
| Review | 7m41s | 12% |
| Other | 1m42s | 3% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test -short ./...` | test | 4 | 2m5s |
| `go run ./cmd/good-vibes verify test-runs` | other | 1 | 1m45s |
| `go run ./cmd/good-vibes verify test` | other | 2 | 46s |
| `go test ./internal/cli/ -count=1` | test | 3 | 43s |
| `go run ./cmd/good-vibes check release-cadence` | other | 5 | 31s |

Duplicate work:

- `go test -short ./...`: 4 runs, 2m5s; the gate ran `test` 9 times, 7m58s.
## Phases

### Phase 1: Check the release config on every PR

Tasks:

- [x] Add `.github/workflows/release-check.yml` that runs `goreleaser check` and `goreleaser build --snapshot --clean` on every pull request and push to `main`, and update `docs/runbooks/release.md` to say CI now runs step 1 and to add `covers` for `.goreleaser.yaml` and `.github/workflows`.

Phase totals: 1 checkpoints, 53s, $0.02, 368961 input / 4378 output / 333658 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `.github/workflows/release-check.yml` that runs `goreleaser check` and…

- Added `.github/workflows/release-check.yml`, which runs `goreleaser check` and
  `goreleaser build --snapshot --clean` on every pull request and every push to `main`, with no path filter.
- Added `covers` entries for `.goreleaser.yaml` and `.github/workflows` to the release runbook.
- Updated the release runbook's step 1 to say CI runs the config check and snapshot build before a merge.

### Phase 2: Cut releases on a schedule and by hand

Tasks:

- [x] Add `tools/nexttag` with table tests over temp git repos, printing the next `v*` tag for `patch` or `minor` and nothing when HEAD is already tagged.
- [x] Add `workflow_call` with a `tag` input to `release.yml`, and add `.github/workflows/cut-release.yml` with the weekly schedule, the `bump` and `dry_run` dispatch inputs, the CI gate, the breaking-notes check, the tag push, and the `release` job that calls `release.yml`.
- [x] Docs: rewrite `docs/runbooks/release.md` around the scheduled and dispatched cut, add its Breaking changes section, the `GITHUB_TOKEN` tag note, and the stalled-schedule check, and add the breaking-change rule to `AGENTS.md` outside the managed block.

Phase totals: 4 checkpoints, 10m1s, $0.55, 3927097 input / 61658 output / 3675187 cache read / 72918 cache write tokens

Checkpoints: task-2, task-3, task-4, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 3: Write `min_version` from init

Tasks:

- [x] Add `config.ReleaseVersion`, pass its minor floor as `templates.Data.MinVersion` from `runInit` into the config template, and reword `RequireVersion`'s error to name `good-vibes.toml` and the upgrade-then-`update` fix; update `docs/reference/config.md` and `docs/guides/getting-started.md` to say init sets the floor.

Phase totals: 3 checkpoints, 12m52s, $0.63, 8789501 input / 55051 output / 8425958 cache read / 74824 cache write tokens

Checkpoints: task-5, phase-3-review-2, phase-3-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 5: Add `config.ReleaseVersion`, pass its minor floor as `templates.Data.MinVersion` from…

- Added `config.ReleaseVersion`, which accepts only a clean canonical `vX.Y.Z` tag, and `config.ReleaseFloor`, which
  turns a release into the minor floor `X.Y.0`.
- `init` now writes `min_version = "<floor>"` on a release build and leaves the commented example on a dev or
  pseudo-version build. `templates.Data` carries the value as `MinVersion`.
- Reworded `RequireVersion`'s error to name `good-vibes.toml` and the upgrade-then-`update` fix.
- Updated the config reference and the getting-started guide to say init sets the floor, and dropped the "once `init`
  writes it" qualifier from the release runbook.
- Kept uninstall able to recognize both the new config and the commented starter an earlier init wrote.

### Phase review fix

- Added a `gosec` suppression to the `writeFile` test helper in `internal/cli/uninstall_test.go`, matching the existing
  `appendFile` helper. `good-vibes verify lint` now passes with 0 issues.
- The uninstall fix from the previous round is unchanged: only the config spec in `planConfigFiles` normalizes the
  generated `min_version` line, so `managedFileItem` stays generic.
- The version and hand-raised-floor subtests still pin the config match, and `go test ./internal/cli/ -run TestUninstall`
  passes.

### Phase 4: Tell people a newer release exists

Tasks:

- [x] Add `internal/upgrade` with the cached latest-release read, the once-a-day refresh and notice rules, and their tests.
- [x] Add the `upgrade_notice` config key, `App.Latest`, and the root pre-run and post-run hooks with the eligibility rules and bounded wait, with CLI tests for each silent case.
- [x] Docs: add an Upgrade section to `docs/guides/install.md` that covers `internal/upgrade` and says how to turn the notice off, regenerate the config keys table, and add the term "Upgrade notice" to `GLOSSARY.md`.

Phase totals: 6 checkpoints, 38m33s, $2.94, 25911979 input / 152963 output / 24935316 cache read / 364337 cache write tokens

Checkpoints: task-6, task-7, task-8, phase-4-review-2, phase-4-review-3, final Review fixes: 2 Integration checks: 0

#### Done

### Task 6: Add `internal/upgrade` with the cached latest-release read, the once-a-day refresh and…

- Added `internal/upgrade` with `Options`, `Cached`, `Refresh`, `Notify`, and `DefaultCachePath`. The cache under
  `os.UserCacheDir()/good-vibes/upgrade.json` holds `checked_at`, `latest`, and `notified_at`.
- `Cached` reports the last known tag and whether the 24-hour refresh is due. A failed fetch still records `checked_at`
  and keeps the last good tag, so an offline machine retries once a day, not once a command.
- `Notify` shows at most once a day, only when the latest clean release is newer than the running version. Malformed,
  prerelease, empty, and non-newer versions are ignored.
- Cache reads and writes are serialized in-process and written with a temp file plus rename, so the background refresh
  and the post-run notice cannot overwrite each other's fields.
- Tests cover an empty and corrupt cache, fresh and stale reads, failed attempts with and without a prior tag,
  malformed cache and API tags, shorthand version normalization, the once-a-day notice, and a refresh preserving the
  notice record.

### Task 7: Add the `upgrade_notice` config key, `App.Latest`, and the root pre-run and post-run…

- Added the top-level `upgrade_notice` key, defaulting to `true` in `internal/config/defaults.toml`, so the normal
  layers turn it off: project or user TOML, `--set upgrade_notice=false`, or `GOOD_VIBES_UPGRADE_NOTICE=false`.
- Added `App.Latest` and root `PersistentPreRun`/`PersistentPostRun` hooks. `internal/cli/upgrade.go` applies the
  eligibility rules, reads the cache, starts one background refresh when due, waits at most 300ms in the post-run hook,
  and prints the once-a-day line to stderr.
- The notice cache sits beside the discovery cache (`upgrade.json` next to `models.json`) so one test temp dir covers
  both and a caller that leaves `CachePath` empty still uses the user cache dir.
- Tests pin every silent case: nil environment, piped streams, `CI`, `GITHUB_ACTIONS`, a dev or pseudo version,
  `upgrade_notice = false`, a same-version release, and a failed command. The grace test proves a blocked read adds no
  notice and no delay past 300ms.
- Regenerated `docs/reference/config.md` for the new key.

### Task 8: Docs: add an Upgrade section to `docs/guides/install.md` that covers `internal/upgrade`…

- Added an **Upgrade** section to `docs/guides/install.md`: the notice line, the 24-hour cache under the user cache
  directory, the clean-release/terminal/no-CI eligibility rules, the silent cases, and both off switches
  (`upgrade_notice = false` and `GOOD_VIBES_UPGRADE_NOTICE=false`), with a pointer to `good-vibes update` for each repo.
- Added `covers: internal/upgrade` to the install guide's front matter, so a change to the notice's behavior puts the
  guide on the docs impact list.
- Added the **Upgrade notice** entry to `GLOSSARY.md`, with the exact line and the two ways to turn it off.
- Ran `good-vibes docs generate config`; it made no changes because the `upgrade_notice` row was already current.

### Phase review fix

- Added a `TestUpgradeNoticeEndToEnd` subtest that sets
  `app.Environ = []string{"GOOD_VIBES_UPGRADE_NOTICE=false"}` and asserts the injected `App.Latest` is never called and
  no upgrade cache file is written.
- The subtest closes the last untested promise of the documented off switch, including the env layer's mapping of
  `GOOD_VIBES_UPGRADE_NOTICE` to the top-level `upgrade_notice` key.
- The round-1 fixes remain in place: `Refresh` records `checked_at` before the fetch, `upgrade.Message` owns the notice
  text, and the fresh-cache and default-read hooks are covered.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: it covers layer order, env naming, profiles, and file locations. The change adds a top-level `upgrade_notice` key and reworks the `min_version` error text and what `init` writes. None of that touches layering, and `GOOD_VIBES_UPGRADE_NOTICE` follows the documented env rule. The key list lives in the config reference, which the change updated. (docs:claude@claude-sonnet-5-5)
- docs/guides/docs-site.md — still true: the `init.go` change only renders `good-vibes.toml` with a `min_version` value. The `--site` flow, the generated files, and the skip-without-`--force` rule are unchanged. (docs:claude@claude-sonnet-5-5)
