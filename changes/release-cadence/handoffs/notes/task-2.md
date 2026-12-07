# Task 2 notes

## Done

- Added `tools/nexttag`, a repo-only Go command that lists `v*` tags merged into `HEAD`, picks the highest release tag,
  counts commits since it, and prints the next tag for `--bump patch|minor`.
- It prints nothing and exits 0 when `HEAD` is already at the latest release tag, prints `v0.1.0` when no release tag
  exists, and refuses a `major` bump.
- Prerelease, shorthand, malformed, and build-metadata tags are ignored; tags on unmerged branches do not count.
- Added table tests over temp git repositories covering first release, tagged `HEAD`, patch and minor bumps, ignored
  tags, an unmerged branch tag, the major refusal, and the CLI's output.

## Deviations

- `golang.org/x/mod/semver` accepts shorthand tags such as `v1.2` as valid semver, which would make a patch cut from
  `v1.2` look like a release tag. The tool requires a full `vX.Y.Z` tag with no prerelease or build metadata, which also
  keeps tags like `v0.5.0+build.7` from becoming the release base.

## Open issues

None.

## Next-phase notes

- `cut-release.yml` can call the tool as `go run ./tools/nexttag --bump "$bump"`, and should treat empty output as
  "nothing to release" and exit 0.
- The tool deliberately has no `--dir` flag; it reads the repository in the current working directory, so run it from
  the checkout root.

## Commit

feat(release): compute the next release tag

The cut workflow needs to decide the next version before it can push a tag. Keeping that math in a tested command,
rather than in shell, makes the scheduled and manual cuts agree on the same tag.
