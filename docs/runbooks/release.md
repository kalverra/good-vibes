---
id: release
title: Release
type: runbook
summary: Cut a tagged release that publishes binaries, checksums, and the Homebrew cask.
tags: [release]
covers:
  - .goreleaser.yaml
  - .github/workflows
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

1. Check the release config and try a local build. CI runs both commands in `release-check.yml` on every pull request
   and every push to `main`, so a broken config fails before it merges. Run them locally while editing:

   ```sh
   goreleaser check
   goreleaser build --snapshot --clean
   ```

2. Preview the release notes before tagging:

   ```sh
   good-vibes release notes --to HEAD
   ```

   This prints the Markdown body the release will use: a Breaking changes section, then one section per area. It lists
   every ADR present at HEAD whose slug was absent at the previous tag, so moving or replacing a file does not list it
   again. With no earlier tag, every ADR is listed, which is expected for the first release. Pass `--from <tag>` to
   override the range, such as on a patch cut from a release branch. Read the body and fix a wrong bullet at its ADR
   before tagging; the workflow builds the notes from the tagged source, so an uncommitted fix does not ship.

3. Choose the next semantic version and tag the commit:

   ```sh
   git tag -a v0.3.0 -m "good-vibes v0.3.0"
   ```

4. Push the tag:

   ```sh
   git push origin v0.3.0
   ```

5. Watch the `release` workflow. Before building binaries, its `Build release notes` step runs
   `good-vibes release notes --to "$GITHUB_REF_NAME"` from the tagged source and writes `$RUNNER_TEMP/release-notes.md`,
   which GoReleaser receives as its release notes file. The commit log no longer builds the body. The notes step runs
   first, so a git or flag error fails the job before anything publishes; a parse warning only prints to the log. The
   workflow then builds darwin and linux binaries for amd64 and arm64, writes the checksums, publishes the GitHub
   release, and pushes the cask to the tap.

6. Confirm the tap received a cask update:

   ```sh
   gh api repos/kalverra/homebrew-tap/commits --jq '.[0].commit.message'
   ```

## Fix a wrong note

A published release body is a copy of the ADR notes, and its links point at files at the tag. Editing an ADR on the
default branch does not change a release that already exists, because the body and the pinned links keep the tagged
version. Edit the release body directly instead:

```sh
gh release view v0.3.0 --json body --jq .body > notes.md
# edit notes.md
gh release edit v0.3.0 --notes-file notes.md
```

If the ADR itself is wrong, fix it in a new commit as well, so the next release reads correctly. If the published body
is empty, check the `Build release notes` step in the workflow log and confirm the file path passed to GoReleaser
matches the one the step wrote.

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
- The release body matches the preview: ADRs added since the previous tag, breaking changes first, grouped by area. If
  it does not, edit the page as [Fix a wrong note](#fix-a-wrong-note) describes.
- `brew update && brew upgrade good-vibes` installs the new version, and `good-vibes --version` prints the tag.
- `go install github.com/kalverra/good-vibes/cmd/good-vibes@<tag>` in a clean `GOBIN` prints that tag from
  `good-vibes --version`, which proves the published module stamps its version.
- `good-vibes check` passes in a repo that uses the release.
