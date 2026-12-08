---
id: release
title: Release
type: runbook
summary: Cut a release on a daily schedule, by dispatch, or by tag, and recover one that goes wrong.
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

A release normally starts on its own. `cut-release.yml` resolves the next bump from the release notes since the last
tag, computes the next tag from the commits since the last one, checks that CI is green, and publishes through
`release.yml`. The daily schedule cuts at 14:00 UTC and takes a `minor` when the range holds a breaking change,
otherwise a `patch`. A dispatch defaults to `auto`, which applies the same rule, and can force a `patch` or a `minor` by
hand, either to ship sooner or to override the computed bump. A person can still push a `v*` tag, and the same
`release.yml` publishes it.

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

1. Do nothing. Every day at 14:00 UTC, `cut-release.yml` runs against `main`.

2. The `tag` job checks out `main` with full history and tags, then resolves the bump. With no `v*` tag merged into
   `HEAD` this is the first release, so the bump stays `patch` and the breaking-change check is skipped. Otherwise the
   job runs `good-vibes release notes --to HEAD`; a `## Breaking changes` section makes the bump `minor`, and its
   absence leaves it `patch`. See [Breaking changes](#breaking-changes).

3. The job runs `go run ./tools/nexttag --bump <resolved>` with that bump. The tool reads the release tags merged into
   `HEAD` and prints the next tag. When `HEAD` already carries the latest release tag it prints nothing, the run writes
   "nothing to release" to its summary, and neither a tag nor a release is created. A no-change day exits before the CI
   gate.

4. Before pushing, the job gates on the latest `test.yml`, `lint.yml`, and `release-check.yml` run for the exact commit
   it would tag. All three must be `completed` and `success`. A pending run counts as not green: the schedule writes a
   skipped summary and tries again the next day. The summary names the workflow that held it back.

5. A green run pushes the annotated tag with `GITHUB_TOKEN`. A tag pushed that way does not start another workflow, so
   the `push: tags` trigger in `release.yml` never fires. Instead the `release` job calls `release.yml` through
   `workflow_call` with the tag as an input, and that run publishes the release.

### Dispatch a cut by hand

Dispatch when you want to ship sooner than the schedule, or to override the computed bump:

```sh
gh workflow run cut-release.yml --field bump=minor
```

`bump` is `auto` (the default), `patch`, or `minor`. `auto` takes the same `minor`-on-breaking-change rule as the
schedule. An explicit `minor` forces a minor bump, and an explicit `patch` fails when the range holds a breaking change.
A dispatch always works from `main`, even when you start it from another branch or ref, so it cannot tag an unmerged
commit. Preview the tag with a dry run, which prints the resolved bump and tag and pushes nothing:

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

A change that breaks something a user depends on carries a `breaking` note. It ships in a `minor` release: the schedule
and an `auto` dispatch read the release notes and resolve the bump to `minor` when the range holds one, so a break does
not freeze releases and never slips into a `patch`. An explicit `patch` dispatch still fails when the range holds one.
The first release is exempt: with no earlier tag every ADR is in range and the first tag is always `v0.1.0`, so the
check is skipped and the cut writes that to its summary.

- Mark the proposal with `breaking` (`good-vibes propose <slug> --breaking "..."`) and say what to do in one sentence.
  `good-vibes done` copies the note into the ADR, and release notes print it under Breaking changes.
- Give `good-vibes update` the migration, or write the manual steps into the note. A person reads the note before
  anything else, so it must stand alone.
- Raise this repo's own `min_version` in the same change, so an older binary fails fast instead of running against a
  half-migrated repo.

## Check for a stalled schedule

GitHub disables a scheduled workflow after 60 days without repository activity, and a pending CI run skips a day without
failing anything. Check the last cut:

```sh
gh run list --workflow cut-release.yml --limit 5
```

If the newest run is older than about two days, re-enable the workflow and dispatch a cut:

```sh
gh workflow enable cut-release.yml
gh workflow run cut-release.yml --field bump=auto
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

- A downloaded archive passes the checks in [Install](../guides/install.md#check-your-work): the Cosign signature over
  `checksums.txt`, one build provenance attestation per archive, and the `shasum` comparison against `checksums.txt`.
  That guide owns the commands; update them there and in `release.yml` together.

- `brew update && brew upgrade good-vibes` installs the new version, and `good-vibes --version` prints the tag.

- `mise use -g github:kalverra/good-vibes` installs the prebuilt binary.

- `go install github.com/kalverra/good-vibes/cmd/good-vibes@<tag>` in a clean `GOBIN` prints that tag from
  `good-vibes --version`, which proves the published module stamps its version.

- `good-vibes check` passes in a repo that uses the release.
