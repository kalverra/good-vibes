## Done

- Added `resolveVersion(stamped, info, ok)` in `cmd/good-vibes/main.go`. The ldflags value wins; otherwise it reads
  `Main.Version`, then the 12-char `vcs.revision` as `dev-<hash>` (with `-dirty` when `vcs.modified` is true), then
  `dev`.
- `main` calls `debug.ReadBuildInfo` once and passes the resolved string to both `cli.App.Version` and
  `fang.WithVersion`.
- Table test `TestResolveVersion` in `cmd/good-vibes/main_test.go` covers every branch in the design's verification
  list: ldflags, unreadable build info, tag, pseudo-version, `+dirty`, `(devel)` with and without a revision, a short
  revision, a modified tree, and an empty `Main.Version`.
- Added `RequireVersion` cases in `internal/config/config_test.go`: a pseudo-version above the minimum passes, a
  `dev-<hash>` value is skipped, and a pseudo-version with an older base fails.

## Deviations

None.

## Open issues

- A checkout build now reports a pseudo-version (or `dev-<hash>`) instead of `dev`, so a repo pinning `min_version`
  above the checkout will refuse to run. This is the intended guard, but the docs task in phase 2 must say so.

## Next-phase notes

- Phase 2 still needs the `mise.toml` `-ldflags` removal and the docs updates (`docs/guides/install.md`,
  `docs/reference/commands.md`, `docs/reference/config.md`, `docs/runbooks/release.md`).
- Verified locally: a plain `go build` prints `v0.0.0-20261204022022-4884d2d6bb74+dirty`, and
  `go build -buildvcs=false` prints `dev`.

## Commit

feat(version): read version from build info

Report the version Go stamps into `go install` and local builds instead of
always printing `dev`. Pseudo-versions also sort above a release, so the
`min_version` guard checks local builds correctly.
