# Task 5

## Done

- Added `config.ReleaseVersion`, which accepts only a clean canonical `vX.Y.Z` tag, and `config.ReleaseFloor`, which
  turns a release into the minor floor `X.Y.0`.
- `init` now writes `min_version = "<floor>"` on a release build and leaves the commented example on a dev or
  pseudo-version build. `templates.Data` carries the value as `MinVersion`.
- Reworded `RequireVersion`'s error to name `good-vibes.toml` and the upgrade-then-`update` fix.
- Updated the config reference and the getting-started guide to say init sets the floor, and dropped the "once `init`
  writes it" qualifier from the release runbook.
- Kept uninstall able to recognize both the new config and the commented starter an earlier init wrote.

## Deviations

- The design names `ReleaseVersion` only. I added `ReleaseFloor` beside it so the semver math and the "is this a release"
  rule stay in `config`, instead of making `cli` import `golang.org/x/mod/semver`.
- `ReleaseVersion` also requires the canonical `vX.Y.Z` form, so shorthand tags such as `v1.2` do not count as a clean
  release. That matches the full-tag rule `tools/nexttag` already uses.
- `uninstall` compares the project config against both the current floor and the old commented form, so upgrading and
  then uninstalling an untouched starter still removes it.

## Open issues

- None for this task. The pre-existing `docs/reference/commands.md` drift recorded in Task 4 remains; this task does not
  touch it.

## Next-phase notes

- Phase 4's upgrade notice should call `config.ReleaseVersion` for its "real release build" rule rather than adding a
  second semver check.
- `docs/reference/config.md` is generated from `internal/config/defaults.toml`. Edit the comment beside the key or the
  Pinning prose there, then run `good-vibes docs generate config`.
- Init writes the floor from `cli.App.Version`, so a test harness with a release version sees `min_version`, while its
  default `"dev"` version can be used to pin the commented path.

## Commit

feat(config): set min_version from init

Init now pins the minor version of the binary that created the repo, so a teammate on an older minor fails fast
instead of running against a half-migrated repo. The clean-release rule is shared with the coming upgrade notice, and
the error names the config file and the upgrade-then-update fix.
