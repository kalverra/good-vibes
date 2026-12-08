---
id: adr-release-signing
title: Sign releases with keyless attestations and cosign
type: decision
summary: Sign release artifacts with GitHub build provenance attestations and keyless Cosign, and document prebuilt mise installs.
area: release
touched:
    - .github/workflows
    - .goreleaser.yaml
related:
    - install
    - release
closed: "2026-12-08"
---

# Sign releases with keyless attestations and cosign

## Context

Every release publishes four binary archives and a SHA-256 checksums file, but nothing cryptographically signs them or
proves they were built by GitHub Actions from this repository. A user downloading a release archive or installing via
Homebrew or `mise` can check the hash against the checksums file, but cannot verify that the checksums file itself was
not tampered with.

At the same time, the install guide only shows `mise` building from source through the Go backend, which requires a Go
toolchain. `mise` can install prebuilt GitHub release binaries directly and automatically verify both checksums and
GitHub build provenance attestations when a release provides them.

Because the first release (`v0.1.0`) has not shipped yet, adding keyless signing now means every published release from
the start carries verifiable provenance, with zero signing keys or secrets to manage.

## Goals and non-goals

**Why now:** The first release is imminent, and keyless OIDC signing adds no ongoing secret rotation while letting
`mise` and `gh` verify every release from `v0.1.0` onward.

**Success looks like:**

- Every release publishes a GitHub build provenance attestation covering the release archives and checksums file,
  verifiable with `gh attestation verify`.
- Every release signs the checksums file using keyless Cosign (GitHub OIDC) and uploads the verification bundle
  alongside the release assets, verifiable with `cosign verify-blob`.
- No long-lived signing keys, GPG keys, or extra repository secrets are required.
- The install guide documents prebuilt `mise` installation via the GitHub backend alongside Homebrew and Go
  (`go install` / `go get -tool`), plus how to verify a release with `gh` or `cosign`.
- The release runbook covers verifying signatures and attestations after a cut.

**Non-goals:**

- macOS Apple Developer code signing and notarization (requires a paid Apple Developer account and certificate secrets;
  Homebrew already strips the quarantine flag, and CLI downloads via `mise` and Go do not set it).
- Windows code signing or GPG key signing.
- Registering in the upstream `mise` tool registry (a follow-up after `v0.1.0` ships).
- Changing release cadence, bump rules, or release notes generation.

## Decision

```mermaid
flowchart LR
  TAG[release tag] --> BUILD[GoReleaser build]
  BUILD --> REL[GitHub Release<br/>archives + checksums]
  REL --> BREW[Homebrew cask]
  MISE[mise user] -.->|compiles from source| GO[Go toolchain]
```

```mermaid
flowchart LR
  TAG[release tag] --> BUILD[GoReleaser build]
  BUILD --> COSIGN[keyless Cosign<br/>sign checksums via OIDC]:::new
  COSIGN --> REL[GitHub Release<br/>archives + checksums + bundle]
  REL --> ATT[GitHub build provenance<br/>attestation via OIDC]:::new
  REL --> BREW[Homebrew cask]
  ATT --> MISE[mise github backend<br/>prebuilt + verified]:::new
  TAG --> GO[go install / go tool<br/>verified by sum.golang.org]
  classDef new stroke-width:3px
```

Sign release artifacts with GitHub build provenance attestations and keyless Cosign over the checksums file, and
document `mise`'s prebuilt GitHub backend alongside Homebrew and Go. Both signing layers use GitHub OIDC tokens from the
release workflow, so there are no private keys to store, back up, or rotate.

The obvious alternative is a long-lived GPG key stored as a GitHub secret. I am not choosing it because managing,
rotating, and distributing a public key is unnecessary maintenance for a solo maintainer when Sigstore/Cosign and GitHub
attestations provide stronger provenance with zero secrets.

The other alternative is macOS Apple Developer signing and notarization. I am not choosing it now because it costs $99
per year, adds certificate secrets and notarization latency to every daily release, and is not needed when teammates
install via Homebrew, `mise`, or Go.

Why `low` complexity: it adds standard OIDC signing steps to the release workflow and GoReleaser config plus install and
runbook documentation, with no Go code or runtime changes. Why `medium` risk: release publishing and OIDC signing only
execute live on a tagged release, though config validation, snapshot builds, and workflow linting catch structural
mistakes before merge.

## Overview

```mermaid
flowchart LR
  CUT[cut-release.yml<br/>grants contents, id-token, attestations]:::new --> REL[release.yml<br/>same three permissions]:::new
  TAG[release tag] --> REL
  REL --> GR[GoReleaser<br/>4 archives + checksums.txt]
  GR --> SIGN[keyless cosign sign-blob<br/>GitHub OIDC, no stored key]:::new
  SIGN --> BUNDLE[checksums.txt.sigstore.json]:::new
  GR --> ATT[build provenance attestations<br/>archives + checksums.txt]:::new
  GR --> GHREL[GitHub Release]
  BUNDLE --> GHREL
  ATT --> GHREL
  GHREL --> BREW[Homebrew cask]
  GHREL --> MISE[mise github backend<br/>prebuilt, verifies checksum + attestation]:::new
  GHREL --> VERIFY[gh attestation verify<br/>cosign verify-blob]:::new
  TAG --> GO[go install / go tool]
  classDef new stroke-width:3px
```

## Consequences

- **Easier:** `mise use -g github:kalverra/good-vibes` installs a prebuilt binary with no Go toolchain, and mise checks
  the archive against `checksums.txt` and the build provenance attestation before installing.
- **Easier:** a download is now traceable to the workflow run that built it, and the signed checksums file closes the
  hole where a tampered archive matched a tampered checksum.
- **Easier:** there are no signing keys, GPG secrets, or certificates to create, store, or rotate; both signing layers
  use short-lived GitHub OIDC tokens.
- **Easier:** one signed checksums file covers all four archives transitively, so the release asset list grows by one
  file instead of four.
- **Easier:** the install guide holds the only copy of the verification commands, and the runbook links to it, so a
  workflow identity change has one doc to edit.
- **Harder:** publishing now depends on Fulcio, Rekor, and GitHub's attestation service. An outage fails the release
  job after the tag exists; re-running the workflow retries signing.
- **Harder:** `cut-release.yml` and `release.yml` must grant the same `id-token` and `attestations` permissions. Drift
  breaks scheduled cuts while direct tag pushes keep working, so the break can stay hidden until a Tuesday.
- **Harder:** the verification commands pin a regexp over `release.yml`'s path. Moving or renaming that workflow breaks
  the install guide and any consumer's verification script.
- **Harder:** maintainers must use cosign v3's bundle-only flags; older `--signature` / `--certificate` recipes no
  longer work.
- **Revisit:** whether attesting each archive separately earns its keep, or the attestation step should consume
  `checksums.txt` through `subject-checksums`.
- **Revisit:** Apple Developer signing and notarization if distribution grows past Homebrew, mise, and Go installs.
- **Revisit:** listing good-vibes in the mise registry so the `github:` prefix becomes optional.

## Alternatives considered

- **A long-lived GPG key in a repository secret.** Rejected: it adds key generation, backup, rotation, and public-key
  distribution for a solo maintainer, and proves less than OIDC-backed Sigstore and GitHub attestations. Zero secrets
  was the point of doing this now.
- **Apple Developer signing and notarization.** Rejected for this change: $99 per year, certificate secrets, and
  notarization latency on every daily release, for a CLI that Homebrew, mise, and Go install without setting the macOS
  quarantine flag. Homebrew's cask already strips it.
- **Signing each archive individually.** Rejected: four extra signature assets buy nothing over signing the checksum
  file, because every archive is covered through its SHA-256 entry.
- **Separate `.sig` and `.pem` outputs.** Not available in the cosign v3 that the installer ships, and the single
  Sigstore bundle is simpler to publish and hand to `cosign verify-blob`.
- **Keeping verification commands in both the install guide and the runbook.** Rejected after the first review: the
  copies drifted risk, so the runbook now states what must pass and links to the install guide's "Check your work".
- **Passing `dist/checksums.txt` to the attestation step via `subject-checksums`.** Deferred rather than rejected: the
  explicit glob list matches the design's stated subjects and keeps the archives attested per file.

## Implementation notes

- The design pinned `sigstore/cosign-installer@v3` and `actions/attest-build-provenance@v2`; both majors were stale.
  The change uses v4 for each, matching every other action in the repo. The v4 attestation action accepts a
  newline-delimited `subject-path`, so the archives and the checksum file share one step.
- cosign v3 only emits signatures through `--bundle`, so the release ships `checksums.txt.sigstore.json` alone. This
  also removed the design's assumption that verification could use `--signature` and `--certificate`.
- None of the signing path has run live. `goreleaser check`, a snapshot build, and `actionlint` prove the config and
  workflows parse; the first tagged release is the first exercise of Fulcio, Rekor, and attestation publishing, since
  `release-check.yml` skips the sign pipe by design.
- A reusable workflow cannot exceed its caller's permissions, so the `cut-release.yml` grant is load-bearing even
  though the file changes look small. Keep the runbook's "change the two files together" note accurate.
- `gh attestation verify` checks one file per call. The docs say to run it once per downloaded archive rather than
  implying one call covers all four.
- mise trusts the GitHub attestation and `checksums.txt`, not the cosign bundle. The bundle stays published for people
  who verify by hand or with cosign.
- The runbook's Verify section names the download checks and links to the install guide, which owns the commands. If
  `release.yml` moves, update the identity regexp there and tell consumers to update their scripts.

## Follow-ups

- After the first signed release, run the full verification set against it: `cosign verify-blob` over
  `checksums.txt`, `gh attestation verify` on each archive, `shasum -a 256 -c`, and
  `mise use -g github:kalverra/good-vibes`. Fix asset naming or mise backend assumptions if reality differs.
- Register good-vibes in the mise tool registry so users can install without the `github:` prefix.
- Add a check that keeps the install guide's identity regexp aligned with `release.yml`'s path, so a workflow rename
  cannot silently break the documented verification commands.
- Decide whether to attest through `subject-checksums` instead of the explicit archive globs.
- Revisit Apple notarization if macOS users report Gatekeeper friction outside Homebrew and mise.
