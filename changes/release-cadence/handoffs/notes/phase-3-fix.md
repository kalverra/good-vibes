# Phase 3 fix notes

## Done

- `planConfigFiles` no longer reads the running version. It renders the single config template and compares after
  `normalizeMinVersion` blanks the `min_version` line in both the file and the template, so an untouched starter from
  any release, including a pre-floor commented example, still matches.
- Removed the `wants` slice and `managedFileItemAny`; the original single-template loop and one `managedFileItem` call
  are back.
- Added uninstall tests for a pre-floor commented config, a config whose floor comes from a different minor than the
  running binary, and a config with another edit that must still ask.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The comparison ignores only the generated `min_version` line. Any other edit to `good-vibes.toml` still asks before
  removal.

## Commit

fix(uninstall): match config regardless of release

Uninstall compared the config against the floor of the binary running it, so an untouched starter stopped matching
after an upgrade or a dev-to-release switch and was reported as edited. Ignoring the generated line makes the match
version-independent and keeps real edits asking.
