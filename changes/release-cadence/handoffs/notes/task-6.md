# Task 6

## Done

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

## Deviations

- The design calls the package a leaf. It imports `config.ReleaseVersion` instead of repeating the "clean release"
  semver rule, matching Task 5's note that the notice shares that rule.
- `Notify` returns false when no cache path exists. Without somewhere to record `notified_at`, showing the notice would
  repeat it on every command, so the notice stays off on a machine with no user cache dir.

## Open issues

- Cross-process writers can still race on the cache file. Writes are atomic so the file never corrupts, but two
  good-vibes commands running at once can lose one process's update. The worst case is one extra fetch or notice; no
  lock file was added.
- `good-vibes check release-cadence` still fails on two generated regions: `docs/reference/commands.md`, the drift
  recorded in Task 4, and `docs/reference/config.md`, whose keys table Task 8 regenerates. `good-vibes docs lint` passes
  with the existing warnings.

## Next-phase notes

- Use one `upgrade.Options` value for `Cached`, `Refresh`, and `Notify` so the cache path and clock agree. The refresh
  goroutine in `PersistentPreRun` should get that same value.
- `Notify` normalizes both versions itself, so the CLI can pass `App.Version` and the cached or refreshed tag directly.
- A refresh due while the command runs may finish after the 300ms grace. `Notify` then uses the cached tag and records
  `notified_at`; the later refresh preserves that record, so the next command does not nag.
- An injected `App.Latest` is not required to write the cache. `Notify` records the shown notice on its own, which keeps
  the CLI tests independent of the refresh path.

## Commit

feat(upgrade): cache the latest release check

The upgrade notice must stay offline on most commands and must not repeat itself. This package keeps the last checked
release under the user cache and answers once a day whether a newer release is out.
