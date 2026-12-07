# Phase 4 fix notes

## Done

- Added a `TestUpgradeNoticeEndToEnd` subtest that sets
  `app.Environ = []string{"GOOD_VIBES_UPGRADE_NOTICE=false"}` and asserts the injected `App.Latest` is never called and
  no upgrade cache file is written.
- The subtest closes the last untested promise of the documented off switch, including the env layer's mapping of
  `GOOD_VIBES_UPGRADE_NOTICE` to the top-level `upgrade_notice` key.
- The round-1 fixes remain in place: `Refresh` records `checked_at` before the fetch, `upgrade.Message` owns the notice
  text, and the fresh-cache and default-read hooks are covered.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Env vars for top-level keys need no double underscore; `GOOD_VIBES_FLOW__KEY` style applies only to sections.

## Commit

test(upgrade): cover the env off switch

The install guide, glossary, and defaults table all promise an environment variable turns the notice off, but only the
TOML key had a test. This pins the env layer's handling of a top-level boolean so a key typo or mapping break fails
loudly.
