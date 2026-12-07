# Phase 4 fix notes

## Done

- `upgrade.Refresh` writes `checked_at` before the request starts and fills `latest` only on success, so a read the CLI
  drops after 300ms still counts as the day's attempt. A new test blocks the server past the context deadline and
  asserts the cache reports not due.
- `upgrade.Message` now owns the notice text and the canonical `have`/`newest` formatting. `Notify` and `Message` share
  one `newer` helper, so `cli` normalizes nothing and only prints the line.
- Removed the dead `if due` branch from `TestRefreshStoresLatest`. The fresh-cache skip is now asserted through the CLI
  hook: with a fresh `upgrade.json`, `beginUpgradeNotice` leaves `pending` nil and makes no request.
- Added a CLI hook test that leaves `App.Latest` nil, points a new `command.upgradeURL` test seam at an `httptest`
  server, and checks that the real `upgrade.Refresh` path writes `latest` into the cache.
- Dropped the duplicate empty-path guards in `readCache`/`writeCache` and the redundant `os.Chmod` in `writeCache`;
  `withDefaults` and `updateCache` already resolve the path and `os.CreateTemp` already makes the file `0600`.

## Deviations

- The design gives `Notify` the whole notice decision. To keep `cli` out of semver formatting, the package also exports
  `Message`, which both formats the line and documents the same normalization rule `Notify` uses. `Notify` keeps its
  designed `bool` signature.

## Open issues

None.

## Next-phase notes

- `command.upgradeURL` exists only as a test seam. Production leaves it empty and the package default GitHub URL applies.
- The upgrade cache now records the attempt before the network call, so a cancelled or timed-out read is still a
  successful "checked today" from `Cached`'s point of view.

## Commit

fix(upgrade): record attempt before fetch

A command that exits after the 300ms grace killed the refresh goroutine before it wrote the cache, so every short
command retried the fetch and waited the full grace. Recording the attempt before the request keeps the once-a-day
promise, and the notice text now comes from the upgrade package so the CLI no longer repeats the version normalization.
