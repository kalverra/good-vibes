## Done

- Dropped `-ldflags` from the `install:local` task in `mise.toml`, so `mise run install:local` takes Go's own version
  stamp. Verified with a temp `GOBIN`: `go install ./cmd/good-vibes` reports
  `v0.0.0-20261204022022-4884d2d6bb74+dirty`.
- Rewrote "Check your work" in `docs/guides/install.md` to name what each path prints: a GoReleaser tag without `v`, the
  `go install @<tag>` tag verbatim, a checkout pseudo-version with its commit and `+dirty`, and `dev` only when Go
  cannot stamp a version.
- Updated the `--version` line in `docs/reference/commands.md` to describe the resolved version instead of the release
  stamp.
- Expanded the Pinning section of `docs/reference/config.md` to say that local builds are checked and that `dev` and
  `dev-<hash>` are skipped because they are not valid semver.
- Added a `go install ...@<tag>` check to the Verify list in `docs/runbooks/release.md`, and corrected the stale
  `RequireVersion` comment in `internal/config/config.go` that said local builds are unversioned.

## Deviations

- `docs lint` enforces per-doc line budgets, and both reference docs grew past theirs. Raised `commands.md` from 777 to
  782 and `config.md` from 930 to 936, and added the new content to each `budget.reason`.

## Open issues

- The release runbook's `go install ...@<tag>` check needs a published tag, so it runs only after the first release.

## Next-phase notes

- Both phase 1 tasks are done. No later phase is listed in the design.
- The only unverified design check left is the post-tag `go install github.com/kalverra/good-vibes/cmd/good-vibes@<tag>`
  run, which belongs to the release runbook.

## Commit

build(version): drop ldflags from local install

Local installs now take Go's own version stamp, which carries the commit and
sorts correctly against min_version instead of git describe's pre-release form.
Docs now say what version each install path reports.
