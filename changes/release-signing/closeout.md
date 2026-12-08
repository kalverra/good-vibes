# Close-out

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
