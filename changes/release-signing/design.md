# Design: Sign releases with keyless attestations and cosign

## Key decisions

- **Approach:** Add keyless Cosign signing of `checksums.txt` in `.goreleaser.yaml` (using `sigstore/cosign-installer`
  in `release.yml`) and GitHub build provenance attestations (`actions/attest-build-provenance`) over `dist/*.tar.gz`
  and `dist/checksums.txt` in `release.yml`, both authenticated via GitHub OIDC (`id-token: write`,
  `attestations: write`). Document `mise`'s prebuilt `github:kalverra/good-vibes` backend and verification commands
  (`gh attestation verify`, `cosign verify-blob`) in `docs/guides/install.md` and `docs/runbooks/release.md`. Ruled out:
  GPG keys (key rotation and secret management overhead) and Apple Developer notarization ($99/yr + cert secrets,
  unnecessary for Homebrew/`mise`/Go CLI installs).
- **Touches:** `.goreleaser.yaml`, `.github/workflows/release.yml`, `.github/workflows/cut-release.yml` (only
  `jobs.release.permissions` so `workflow_call` grants OIDC and attestation permissions), `docs/guides/install.md`, and
  `docs/runbooks/release.md`. Must not change: `.github/workflows/release-check.yml`, `tools/nexttag`, Go source code,
  or release notes generation.
- **Done when:** `goreleaser check`, `goreleaser build --snapshot --clean`, `actionlint`, and
  `good-vibes check release-signing` pass; and after a tagged release, `checksums.txt.sigstore.json` is attached to the
  GitHub release, `cosign verify-blob` succeeds, `gh attestation verify` succeeds on a downloaded archive, and
  `mise use -g github:kalverra/good-vibes` installs the prebuilt binary.

## Context

The release pipeline currently produces unsigned archives and checksums:

- `.goreleaser.yaml` builds four archives (`darwin`/`linux` x `amd64`/`arm64`), writes `checksums.txt`, and publishes
  the Homebrew cask to `kalverra/homebrew-tap` (with a post-install `xattr` hook to strip `com.apple.quarantine` on
  macOS). It has no `signs:` section.
- `.github/workflows/release.yml` runs on `push: tags: ["v*"]` and `workflow_call` from `cut-release.yml`. It currently
  requests only `permissions: contents: write`.
- `.github/workflows/cut-release.yml` invokes `release.yml` via `workflow_call` with `jobs.release.permissions` set to
  `contents: write`. In GitHub Actions, a reusable workflow cannot escalate beyond the permissions granted by its caller
  job.
- `.github/workflows/release-check.yml` runs `goreleaser check` and `goreleaser build --snapshot --clean` on every PR
  and push to `main`. `goreleaser check` validates `.goreleaser.yaml` without invoking external signers, and
  `goreleaser build --snapshot` skips the `sign` pipe, so `release-check.yml` does not need `cosign` or OIDC tokens.
- `docs/guides/install.md` documents Homebrew, `go install`, `go get -tool`, and `mise` via the `go:` backend (which
  compiles from source), plus `shasum` verification of `checksums.txt`.

## Approach

### Signing and attestation flow

```mermaid
sequenceDiagram
  participant Caller as cut-release.yml or tag push
  participant Rel as release.yml (OIDC + attestations)
  participant GR as GoReleaser + Cosign
  participant GH as GitHub Releases & Attestations

  Caller->>Rel: start (contents:write, id-token:write, attestations:write)
  Rel->>Rel: install cosign (sigstore/cosign-installer)
  Rel->>GR: goreleaser release --clean
  GR->>GR: build 4 tar.gz archives + dist/checksums.txt
  GR->>GR: cosign sign-blob --bundle=checksums.txt.sigstore.json --yes
  GR->>GH: upload archives, checksums.txt, checksums.txt.sigstore.json + tap cask
  Rel->>GH: actions/attest-build-provenance on dist/*.tar.gz + dist/checksums.txt
```

### 1. GoReleaser keyless Cosign config (`.goreleaser.yaml`)

Add a `signs:` block that signs `checksums.txt` using Cosign's keyless OIDC flow and writes a single self-contained
Sigstore bundle (`checksums.txt.sigstore.json`):

```yaml
signs:
  - cmd: cosign
    signature: "${artifact}.sigstore.json"
    args:
      - sign-blob
      - "--bundle=${signature}"
      - "${artifact}"
      - "--yes"
    artifacts: checksum
    output: true
```

Signing `checksums.txt` (rather than each archive individually) keeps the release asset list clean—one extra file
(`checksums.txt.sigstore.json`) covers all four archives transitively via their SHA-256 hashes. Using `--bundle` emits
the modern Sigstore bundle format instead of separate `.sig` and `.pem` files.

### 2. Workflow permissions and steps (`.github/workflows/release.yml`, `.github/workflows/cut-release.yml`)

- In `.github/workflows/release.yml`:
  - Expand top-level `permissions:` to include `contents: write`, `id-token: write`, and `attestations: write`.
  - Add a `sigstore/cosign-installer@v3` step before `Run GoReleaser`.
  - Add an `actions/attest-build-provenance@v2` step after `Run GoReleaser` targeting `dist/*.tar.gz` and
    `dist/checksums.txt`.
- In `.github/workflows/cut-release.yml`:
  - Add `id-token: write` and `attestations: write` to `jobs.release.permissions` alongside `contents: write`. Leave the
    `tag` job's permissions unchanged (least privilege).

### 3. Install and runbook docs (`docs/guides/install.md`, `docs/runbooks/release.md`)

- In `docs/guides/install.md`:
  - Update the `mise` step to lead with the prebuilt GitHub backend (`"github:kalverra/good-vibes" = "latest"` /
    `mise use -g github:kalverra/good-vibes`, which needs no Go toolchain and verifies checksums and GitHub
    attestations), keeping `"go:github.com/kalverra/good-vibes/cmd/good-vibes"` as the build-from-source option.
  - Expand `Check your work` with both `gh attestation verify` and `cosign verify-blob` commands. Because `release.yml`
    can run either via `workflow_call` from `cut-release.yml` (identity ref `refs/heads/main`) or via `push: tags`
    (identity ref `refs/tags/v...`), use
    `--certificate-identity-regexp "^https://github\.com/kalverra/good-vibes/\.github/workflows/release\.yml@"` and
    `--certificate-oidc-issuer "https://token.actions.githubusercontent.com"`.
- In `docs/runbooks/release.md`:
  - Mention `checksums.txt.sigstore.json` and build provenance attestations in Purpose and Verify, with the
    `gh attestation verify` and `cosign verify-blob` checks.

## Verification

- Run `goreleaser check`, `goreleaser build --snapshot --clean`, `actionlint`, `good-vibes docs lint`, `rumdl check`,
  and `good-vibes check release-signing`.
- After the first tagged release (via `cut-release.yml` or a tag push):
  - Confirm the GitHub release page lists `checksums.txt.sigstore.json` alongside the four `.tar.gz` archives and
    `checksums.txt`.
  - Download an archive and `checksums.txt` + `checksums.txt.sigstore.json`, then verify:
    - `gh attestation verify good-vibes_<ver>_<os>_<arch>.tar.gz --repo kalverra/good-vibes`
    - `cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp "^https://github\.com/kalverra/good-vibes/\.github/workflows/release\.yml@" --certificate-oidc-issuer "https://token.actions.githubusercontent.com" checksums.txt`
    - `shasum -a 256 -c checksums.txt --ignore-missing`
  - Confirm `mise use -g github:kalverra/good-vibes` installs the prebuilt binary cleanly.

## Risks

- **Reusable workflow permission mismatch:** If `cut-release.yml` omits `id-token: write` or `attestations: write` on
  `jobs.release`, scheduled cuts will fail at signing or attestation time even though direct tag pushes work.
  Mitigation: explicitly grant both permissions on `jobs.release` in `cut-release.yml` and validate with `actionlint`.
- **Cosign or Sigstore transient outage during release:** Keyless signing calls Fulcio/Rekor; an outage fails the
  release job before publishing. Mitigation: the tag is already pushed and re-running the failed workflow retries
  signing cleanly.
- **Certificate identity mismatch between `workflow_call` and `push: tags`:** Using an exact `--certificate-identity`
  tied to `@refs/tags/...` would fail verification on cuts invoked by `cut-release.yml` (`@refs/heads/main`).
  Mitigation: document `--certificate-identity-regexp` matching `release.yml@` on either ref.

## TODO

### Phase 1: Add keyless Cosign signing, GitHub attestations, and mise/verification docs

Complexity: low (localized GoReleaser, GitHub Actions workflow, and documentation updates following standard OIDC
signing patterns, with no Go package or runtime changes)

Risk: medium (changes the live release workflow and OIDC permissions, which are only exercised end-to-end on a real tag
cut; local checks cover schema, snapshot build, and workflow syntax)

- [x] Add keyless Cosign signing of `checksums.txt` (`signs:` with `--bundle=${signature}`) to `.goreleaser.yaml`, add
      `id-token: write`, `attestations: write`, `sigstore/cosign-installer@v3`, and `actions/attest-build-provenance@v2`
      (covering `dist/*.tar.gz` and `dist/checksums.txt`) to `.github/workflows/release.yml`, grant `id-token: write`
      and `attestations: write` on `jobs.release` in `.github/workflows/cut-release.yml`, and verify with
      `goreleaser check`, `goreleaser build --snapshot --clean`, and `actionlint`.
- [x] Update `docs/guides/install.md` to document `mise` prebuilt binary installation (`github:kalverra/good-vibes`)
  alongside Homebrew and Go plus `gh attestation verify` and `cosign verify-blob` verification steps, and update
  `docs/runbooks/release.md` to include the signed bundle and attestation verification checks; verify with
  `good-vibes docs lint` and `rumdl check`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
