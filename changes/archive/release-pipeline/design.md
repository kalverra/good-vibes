# Design: Release pipeline and Homebrew tap

## Context

The binary has no release artifacts. `main.version` is a `var` set to `dev`, and `cli.App.Version` already carries it into config checks and the `min_version` guard, but nothing stamps it. There is no `.github/` folder, no goreleaser config, and the git repo has no remote.

The module path is `github.com/kalverra/good-vibes`, so the release target is that repository. The owner's tap is `kalverra/homebrew-tap`.

## Approach

### Build config

`.goreleaser.yaml` uses the v2 schema:

- Build `./cmd/good-vibes` with `CGO_ENABLED=0` for `linux` and `darwin`, `amd64` and `arm64`.
- `-ldflags "-s -w -X main.version={{ .Version }}"`, which is the variable `main.go` already declares.
- Archives named `good-vibes_<version>_<os>_<arch>.tar.gz`, plus the default `checksums.txt`.
- A changelog that drops `docs:`, `test:`, `ci:`, and `chore:` commits.
- A `homebrew_casks` entry: tap `kalverra/homebrew-tap`, token from `HOMEBREW_TAP_GITHUB_TOKEN`, and a post-install hook that strips the macOS quarantine flag. Casks are the current Homebrew path; goreleaser deprecated formula generation in v2.10.

The release target is the one place that knows the repository and tap names. Nothing else repeats them.

### Version reporting

Cobra already supports a version flag. `cli.New` sets `root.Version = app.Version`, so `good-vibes --version` prints the stamped build. A snapshot build reports the snapshot version; a plain `go build` keeps `dev`. This makes the tool useful in bug reports, and it is the first thing to check after a release.

### Workflow

`.github/workflows/release.yml` runs on a `v*` tag:

1. Checkout with full history, so the changelog can see commits.
2. Set up Go from `go.mod`.
3. Run `goreleaser release --clean` with `GITHUB_TOKEN` and `HOMEBREW_TAP_GITHUB_TOKEN`.

The job asks for `contents: write` and nothing else. The tap token is a separate secret because `GITHUB_TOKEN` cannot write to another repository. A classic token needs `repo` scope; a fine-grained token needs contents write on the tap.

### Local verification

Without a remote, publishing cannot run. The release procedure is checked locally with `goreleaser check` and `goreleaser build --snapshot --clean`, and the workflow with `actionlint` (already part of the pre-commit hook). The runbook names the remote and the secret as the preconditions the owner must supply.

## Risks

- Publishing is unverified until a remote exists and the tap secret is set. The first tagged release is the real test; the runbook's verify step covers it.
- A token without write access to the tap fails the brew step after the GitHub release is already published. The release can be re-run, because goreleaser replaces its own release artifacts and formula commit.
- macOS binaries are unsigned. Homebrew removes the quarantine flag on install, and `go install` builds locally, so this does not block the supported paths. Direct downloads may need `xattr -d com.apple.quarantine`.
- goreleaser v3 may change the schema. The workflow pins `~> v2`, so a major upgrade is deliberate.
- The changelog depends on commit messages. The repo already uses `feat:` and `docs:` prefixes; inconsistent messages make a noisy changelog but never break the build.

## TODO

### Phase 1: Build config and version

- [x] Add `.goreleaser.yaml` with the builds, archives, checksums, changelog, and Homebrew cask
- [x] Wire `--version` through cobra and test it
- [x] Run `goreleaser check` and `goreleaser build --snapshot --clean`
- [x] Docs: none (the build config ships with the install docs in phase 2)

### Phase 2: Release workflow and tap

- [x] Add `.github/workflows/release.yml` with the tag trigger, permissions, and both tokens
- [x] Run `actionlint` on the workflow
- [x] Docs: add docs/guides/install.md and docs/runbooks/release.md
- [x] Docs: update the README install section and docs/reference/commands.md

### Phase 3: Close the change

- [x] Run the full test suite, lint, `typos`, `docs index`, and `check`
- [x] Write `changes/release-pipeline/handoffs/phase-3.md`
- [x] Finish this change with `good-vibes done release-pipeline`
- [x] Docs: regenerate docs/llms.txt and review the generated ADR
