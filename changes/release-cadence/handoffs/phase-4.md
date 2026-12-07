# Phase 4: Phase 4: Tell people a newer release exists

## Done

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

## Deviations

### Task 6

- The design calls the package a leaf. It imports `config.ReleaseVersion` instead of repeating the "clean release"
  semver rule, matching Task 5's note that the notice shares that rule.
- `Notify` returns false when no cache path exists. Without somewhere to record `notified_at`, showing the notice would
  repeat it on every command, so the notice stays off on a machine with no user cache dir.

### Task 7

- A `bytes.Buffer` cannot look like a terminal, so the end-to-end hook tests use `/dev/null`, which is a character
  device, and read `notified_at` from the cache to prove the notice showed. The message text itself is pinned by a
  direct hook test with a buffer.
- The design gives `docs/reference/config.md` to Task 8, but adding the key made that generated region fail its check.
  I regenerated it here rather than leave the tree red.
- Task 5's `min_version` paragraph in `defaults.toml` was wrapped narrower than `rumdl` reflows to, so docgen and the
  markdown fixer rewrote it back and forth. I re-wrapped that paragraph to 120 columns so both checks stay green.

## Open issues

### Task 6

- Cross-process writers can still race on the cache file. Writes are atomic so the file never corrupts, but two
  good-vibes commands running at once can lose one process's update. The worst case is one extra fetch or notice; no
  lock file was added.
- `good-vibes check release-cadence` still fails on two generated regions: `docs/reference/commands.md`, the drift
  recorded in Task 4, and `docs/reference/config.md`, whose keys table Task 8 regenerates. `good-vibes docs lint` passes
  with the existing warnings.

### Task 7

- `good-vibes check release-cadence` still fails on one generated region: `docs/reference/commands.md`, the drift
  recorded in Task 4. `docs/reference/config.md` now matches its generator, and `good-vibes docs lint` passes with the
  existing warnings.
- An eligible command loads config twice: once for eligibility, once for its own work. The first load is silent and
  cheap, but it is a second read of every layer.
- Cross-process cache writers can still lose an update, as Task 6 recorded. The notice records its own `notified_at`,
  so the worst case stays one extra fetch or one repeated line.

### Task 8

- `good-vibes check release-cadence` still fails on one generated region: `docs/reference/commands.md`, the missing
  keybinding-row drift recorded in Task 4. This task does not touch the commands reference.
- `good-vibes docs lint` reports the three existing warnings: the short `build-version` summary, the hand-written
  `change-files` reference, and the over-cap `orchestration` area.

## Next-phase notes

### Task 6

- Use one `upgrade.Options` value for `Cached`, `Refresh`, and `Notify` so the cache path and clock agree. The refresh
  goroutine in `PersistentPreRun` should get that same value.
- `Notify` normalizes both versions itself, so the CLI can pass `App.Version` and the cached or refreshed tag directly.
- A refresh due while the command runs may finish after the 300ms grace. `Notify` then uses the cached tag and records
  `notified_at`; the later refresh preserves that record, so the next command does not nag.
- An injected `App.Latest` is not required to write the cache. `Notify` records the shown notice on its own, which keeps
  the CLI tests independent of the refresh path.

### Task 7

- Task 8: the config keys table is already current, so `good-vibes docs generate config` should be a no-op. It still
  needs the install guide's Upgrade section and the "Upgrade notice" glossary term.
- Keep the terminal rule strict. A developer piping output or running in CI sees no notice, and that is intended;
  weakening it would put network work behind scripts and agent runs.
- `App.Latest` is a test seam and does not write the cache. `Notify` records the shown notice on its own, so a CLI test
  needs no refresh path.

### Task 8

- That was the last task in Phase 4. The change is ready for its close-out; no later task needs these files.
- The install guide and `GLOSSARY.md` both show the notice example in a `text` fence. The command and flag name rules
  read inline code spans only, and a span such as `good-vibes v0.5.0 is out` reads as an invalid command named `v`.
  Keep the example fenced when editing either doc.

### Phase review fix

- Env vars for top-level keys need no double underscore; `GOOD_VIBES_FLOW__KEY` style applies only to sections.

## Files touched

- `GLOSSARY.md`
- `docs/guides/install.md`
- `docs/reference/config.md`
- `internal/cli/cli.go`
- `internal/cli/upgrade.go`
- `internal/cli/upgrade_internal_test.go`
- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/upgrade/cache.go`
- `internal/upgrade/upgrade.go`
- `internal/upgrade/upgrade_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, task-8, phase-4-review-2, phase-4-review-3
- Verify: verify passed: gv-fix reused, lint 1.3s, markdown reused, test 19.1s, test-runs 46.9s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 3 of 3; verify failures: 0
