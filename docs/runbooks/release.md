---
id: release
title: Release
type: runbook
summary: Cut a tagged release that publishes binaries, checksums, and the Homebrew cask.
tags: [release]
---

# Release

## Purpose

Publish one version of good-vibes: GitHub release archives, `checksums.txt`, and an updated Homebrew cask in the tap.

## Preconditions

- A git remote named `origin` pointing at `github.com/kalverra/good-vibes`.
- A repository secret `HOMEBREW_TAP_GITHUB_TOKEN` with contents write access to `kalverra/homebrew-tap`. A classic token
  needs `repo`; a fine-grained token needs contents write on the tap. `GITHUB_TOKEN` cannot cross repositories.
- A clean working tree on the default branch, with `go test ./...` and `good-vibes check` passing.
- The tap repository `kalverra/homebrew-tap` exists.

## Steps

1. Check the release config and try a local build:

   ```sh
   goreleaser check
   goreleaser build --snapshot --clean
   ```

2. Choose the next semantic version and tag the commit:

   ```sh
   git tag -a v0.3.0 -m "good-vibes v0.3.0"
   ```

3. Push the tag:

   ```sh
   git push origin v0.3.0
   ```

4. Watch the `release` workflow. It builds darwin and linux binaries for amd64 and arm64, writes the checksums,
   publishes the GitHub release, and pushes the cask to the tap.

5. Confirm the tap received a cask update:

   ```sh
   gh api repos/kalverra/homebrew-tap/commits --jq '.[0].commit.message'
   ```

## Rollback

- Before the workflow finishes: delete the tag locally and remotely, fix the problem, and tag again.

  ```sh
  git tag -d v0.3.0
  git push origin :refs/tags/v0.3.0
  ```

- After the release exists: delete the GitHub release and the tag, then revert the tap commit that points at the bad
  version. Homebrew users who installed it keep the old binary until they upgrade.

- A failed tap push after a successful GitHub release can be recovered by re-running the workflow; it replaces its own
  release artifacts and cask commit.

## Verify

- The release page lists four archives (darwin and linux, amd64 and arm64) plus `checksums.txt`.
- `brew update && brew upgrade good-vibes` installs the new version, and `good-vibes --version` prints the tag.
- `go install github.com/kalverra/good-vibes/cmd/good-vibes@<tag>` in a clean `GOBIN` prints that tag from
  `good-vibes --version`, which proves the published module stamps its version.
- `good-vibes check` passes in a repo that uses the release.
