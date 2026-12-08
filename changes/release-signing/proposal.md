---
slug: release-signing
status: implementing
created: "2026-12-07"
summary: Sign release artifacts with GitHub build provenance attestations and keyless Cosign, and document prebuilt mise installs.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-08T00:41:12Z"
area: release
complexity: low
risk: medium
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
