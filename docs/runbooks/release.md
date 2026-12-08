---
id: release
title: Release
type: runbook
summary: Cut a release on a weekly schedule, by dispatch, or by tag, and recover one that goes wrong.
tags: [release]
covers:
  - .goreleaser.yaml
  - .github/workflows
---

# Release

## Purpose

Publish one version of good-vibes: GitHub release archives, `checksums.txt` and its keyless Cosign signature
(`checksums.txt.sigstore.json`), a GitHub build provenance attestation for each archive and the checksums file, and an
updated Homebrew cask in the tap.

A release normally starts on its own. `cut-release.yml` computes the next tag from the commits since the last one,
checks that CI is green, and publishes through `release.yml`. The weekly schedule cuts a patch every Tuesday at 14:00
UTC. A dispatch cuts a patch or a minor by hand, either to ship sooner or to carry a breaking change. A person can still
push a `v*` tag, and the same `release.yml` publishes it.

## Preconditions

- A git remote named `origin` pointing at `github.com/kalverra/good-vibes`.
- A repository secret `HOMEBREW_TAP_GITHUB_TOKEN` with contents write access to `kalverra/homebrew-tap`. A classic token
  needs `repo`; a fine-grained token needs contents write on the tap. `GITHUB_TOKEN` cannot cross repositories.
- The tap repository `kalverra/homebrew-tap` exists.
- Tag rulesets allow GitHub Actions to push. The cut tags with `GITHUB_TOKEN`, which a ruleset that blocks the Actions
  actor also blocks; add a bypass for GitHub Actions, or the `tag` job fails before anything publishes.
- `test.yml`, `lint.yml`, and `release-check.yml` pass on `main`, which is the only commit a cut will tag.
- `release-check.yml` runs `goreleaser check` and `goreleaser build --snapshot --clean` on every pull request and push
  to `main`, so a broken release config fails before it merges. Run both commands locally while editing the config.
- `release.yml` asks for `id-token: write` and `attestations: write` so cosign can sign and GitHub can store the
  attestations. `cut-release.yml` grants the same two permissions on `jobs.release`, because a called workflow cannot
  ask for more than its caller allows. Change the two files together when you change permissions.

## Steps

### Cut on the schedule

1. Do nothing. Every Tuesday at 14:00 UTC, `cut-release.yml` runs against `main`.

2. The `tag` job checks out `main` with full history and tags, then runs `go run ./tools/nexttag --bump patch`. The tool
   reads the release tags merged into `HEAD` and prints the next tag. When `HEAD` already carries the latest release tag
   it prints nothing, the run writes "nothing to release" to its summary, and neither a tag nor a release is created.

3. Before pushing, the job gates on the latest `test.yml`, `lint.yml`, and `release-check.yml` run for the exact commit
   it would tag. All three must be `completed` and `success`. A pending run counts as not green: the schedule writes a
   skipped summary and tries again next week. The summary names the workflow that held it back.

4. For a patch cut, the job also runs `good-vibes release notes --to HEAD` and refuses the cut when the body holds a
   Breaking changes section. See [Breaking changes](#breaking-changes).

5. A green run pushes the annotated tag with `GITHUB_TOKEN`. A tag pushed that way does not start another workflow, so
   the `push: tags` trigger in `release.yml` never fires. Instead the `release` job calls `release.yml` through
   `workflow_call` with the tag as an input, and that run publishes the release.

### Dispatch a cut by hand

Dispatch when you want to ship sooner than the schedule, or when the range holds a breaking change:

```sh
gh workflow run cut-release.yml --field bump=minor
```

`bump` is `patch` or `minor`. A dispatch always works from `main`, even when you start it from another branch or ref, so
it cannot tag an unmerged commit. Preview the tag with a dry run, which prints it and pushes nothing:

```sh
gh workflow run cut-release.yml --field dry_run=true
```

A failed gate fails a dispatch instead of skipping it, so the person who started the run sees the problem. Re-run the
cut once CI is green.

### Cut by pushing a tag

A tag push still works, and `release.yml` publishes it through `push: tags`. It skips both the CI gate and the
breaking-change check, so the person pushing owns those steps:

1. Preview the notes and fix a wrong bullet at its ADR before tagging:

   ```sh
   good-vibes release notes --to HEAD
   ```

   The body is the one the release will use: a Breaking changes section, then one section per area. It lists every ADR
   present at HEAD whose slug was absent at the previous tag, so with no earlier tag every ADR is listed. That is
   expected for the first release.

2. Tag the commit and push:

   ```sh
   git tag -a v0.4.0 -m "good-vibes v0.4.0"
   git push origin v0.4.0
   ```

3. Watch the `release` workflow. Its `Build release notes` step writes the notes from the tagged source, so an
   uncommitted fix does not ship. The workflow then builds darwin and linux binaries for amd64 and arm64, writes the
   checksums, signs them with cosign, attests the archives, publishes the GitHub release, and pushes the cask to the
   tap.

## Breaking changes

A change that breaks something a user depends on carries a `breaking` note. It ships in a hand-dispatched `minor`
release, never in a scheduled patch: the schedule cannot tell a break from a fix, so it always cuts a patch, and the
`tag` job fails when the range holds one. The first release is exempt: with no earlier tag every ADR is in range and the
first tag is always `v0.1.0`, so the check is skipped and the cut writes that to its summary.

- Mark the proposal with `breaking` (`good-vibes propose <slug> --breaking "..."`) and say what to do in one sentence.
  `good-vibes done` copies the note into the ADR, and release notes print it under Breaking changes.
- Give `good-vibes update` the migration, or write the manual steps into the note. A person reads the note before
  anything else, so it must stand alone.
- Raise this repo's own `min_version` in the same change, so an older binary fails fast instead of running against a
  half-migrated repo.

## Check for a stalled schedule

GitHub disables a scheduled workflow after 60 days without repository activity, and a pending CI run skips a week
without failing anything. Check the last cut:

```sh
gh run list --workflow cut-release.yml --limit 5
```

If the newest run is older than about eight days, re-enable the workflow and dispatch a cut:

```sh
gh workflow enable cut-release.yml
gh workflow run cut-release.yml --field bump=patch
```

## Fix a wrong note

A published release body is a copy of the ADR notes, and its links point at files at the tag. Editing an ADR on the
default branch does not change a release that already exists, because the body and the pinned links keep the tagged
version. Edit the release body directly instead:

```sh
gh release view v0.4.0 --json body --jq .body > notes.md
# edit notes.md
gh release edit v0.4.0 --notes-file notes.md
```

If the ADR itself is wrong, fix it in a new commit as well, so the next release reads correctly. If the published body
is empty, check the `Build release notes` step in the workflow log and confirm the file path passed to GoReleaser
matches the one the step wrote.

## Rollback

- Before the workflow finishes: delete the tag locally and remotely, fix the problem, and tag again. A cut tags `main`,
  so revert `main` before dispatching a new cut.

  ```sh
  git tag -d v0.4.0
  git push origin :refs/tags/v0.4.0
  ```

- After the release exists: delete the GitHub release and the tag, then revert the tap commit that points at the bad
  version. Homebrew users who installed it keep the old binary until they upgrade.

- A failed tap push after a successful GitHub release can be recovered by re-running the workflow; it replaces its own
  release artifacts and cask commit.

## Verify

- The release page lists four archives (darwin and linux, amd64 and arm64), `checksums.txt`, and
  `checksums.txt.sigstore.json`.

- The release body matches the preview: ADRs added since the previous tag, breaking changes first, grouped by area. If
  it does not, edit the page as [Fix a wrong note](#fix-a-wrong-note) describes.

- The signature over `checksums.txt` verifies against the release workflow identity. Download `checksums.txt` and
  `checksums.txt.sigstore.json`, then run:

  ```sh
  cosign verify-blob \
    --bundle checksums.txt.sigstore.json \
    --certificate-identity-regexp "^https://github\.com/kalverra/good-vibes/\.github/workflows/release\.yml@" \
    --certificate-oidc-issuer "https://token.actions.githubusercontent.com" \
    checksums.txt
  ```

- Each archive carries a build provenance attestation. Run this once per downloaded archive:

  ```sh
  gh attestation verify "good-vibes_<version>_<os>_<arch>.tar.gz" --repo kalverra/good-vibes
  ```

- `shasum -a 256 -c checksums.txt --ignore-missing` passes for the archives you downloaded.

- `brew update && brew upgrade good-vibes` installs the new version, and `good-vibes --version` prints the tag.

- `mise use -g github:kalverra/good-vibes` installs the prebuilt binary. mise checks the archive against `checksums.txt`
  and the GitHub attestation before it installs.

- `go install github.com/kalverra/good-vibes/cmd/good-vibes@<tag>` in a clean `GOBIN` prints that tag from
  `good-vibes --version`, which proves the published module stamps its version.

- `good-vibes check` passes in a repo that uses the release.
