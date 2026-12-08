# Phase 1: Phase 1: Add keyless Cosign signing, GitHub attestations, and mise/verification docs

## Done

### Task 1: Add keyless Cosign signing of `checksums.txt` (`signs:` with `--bundle=${signature}`)…

- `.goreleaser.yaml` now has a `signs:` block that runs `cosign sign-blob --bundle=${signature}` over
  `artifacts: checksum` and writes `checksums.txt.sigstore.json` as a published asset.
- `.github/workflows/release.yml` grants `id-token: write` and `attestations: write`, installs cosign with
  `sigstore/cosign-installer@v4` before GoReleaser, and attests `dist/*.tar.gz` plus `dist/checksums.txt` with
  `actions/attest-build-provenance@v4`.
- `.github/workflows/cut-release.yml` grants `id-token: write` and `attestations: write` on `jobs.release`, so the
  `workflow_call` path does not lose the OIDC token.
- `goreleaser check`, `goreleaser build --snapshot --clean`, and `actionlint` all pass.

### Task 2: Update `docs/guides/install.md` to document `mise` prebuilt binary installation…

- `docs/guides/install.md` now leads the mise path with `mise use -g github:kalverra/good-vibes`, which installs the
  prebuilt archive and verifies it with mise, and keeps the `go:` backend as the build-from-source option.
- The install guide's "Check your work" section verifies a manual download three ways: `gh attestation verify` per
  archive, `cosign verify-blob --bundle` over `checksums.txt` with the release workflow identity regexp, and
  `shasum -a 256 -c`.
- `docs/runbooks/release.md` names `checksums.txt.sigstore.json` and the build provenance attestations in Purpose, the
  tag-push steps, and Preconditions (the OIDC and attestation permissions shared with `cut-release.yml`).
- The runbook's Verify section adds the cosign bundle check, the per-archive `gh attestation verify` check, a checksum
  check, and the `mise` install check.
- `good-vibes verify docs` and `good-vibes verify markdown` pass; the docs lint reports only its three existing
  warnings. `good-vibes fix` refreshed `docs/llms.txt` to the new install summary.

## Deviations

### Task 1

The design names `sigstore/cosign-installer@v3` and `actions/attest-build-provenance@v2`. Both are stale: the current
majors are cosign-installer v4 and attest-build-provenance v4, and every other action in this repo tracks the latest
major (checkout@v7, setup-go@v7, goreleaser-action@v7). Used v4 for both. The v4 attest action takes the same
`subject-path` input and accepts a newline-delimited list, so the two paths go in one step.

cosign v3 (what v4 of the installer ships) only emits signatures through `--bundle`, which the config already uses;
there is no separate `.sig`/`.pem` output anymore, matching the single-file design.

## Open issues

### Task 1

- None of this can be exercised until a real tagged release runs: keyless signing needs a GitHub OIDC token and network
  access to Fulcio/Rekor.
- The attestation action can also consume `dist/checksums.txt` via `subject-checksums`, which would skip per-file glob
  expansion. Left the explicit glob list because the design asks for the archives and the checksum file as subjects.

### Task 2

- The mise and verification commands cannot run until a signed release exists. `mise use -g github:kalverra/good-vibes`
  should be tried against the first release that ships `checksums.txt` and the attestations.

## Next-phase notes

### Task 1

- `cosign verify-blob` in cosign v3 requires `--bundle`; `--signature`/`--certificate` are gone. Task 2's docs should
  pass `--bundle checksums.txt.sigstore.json` with `--certificate-identity-regexp` and `--certificate-oidc-issuer`.
- The release asset is named `checksums.txt.sigstore.json` (no `.sig` or `.pem` alongside it).
- `gh attestation verify <archive> --repo kalverra/good-vibes` works per file, so say "run it once per downloaded
  archive" rather than implying one call covers all four.

### Task 2

- mise trusts the GitHub attestation and `checksums.txt`, not `checksums.txt.sigstore.json`. The cosign bundle is for
  people who verify by hand or with cosign; keep publishing it even if mise covers the common path.
- The install guide and runbook use the same identity regexp. If `release.yml` moves or is renamed, both must change,
  and so must the identity in any consumer's verification script.
- `gh attestation verify` checks one file per call, so keep the "once per downloaded archive" wording.

## Files touched

- `.github/workflows/cut-release.yml`
- `.github/workflows/release.yml`
- `.goreleaser.yaml`
- `docs/decisions/agents/agent-effort-levels.md`
- `docs/decisions/release/release-cadence.md`
- `docs/guides/install.md`
- `docs/llms.txt`
- `docs/runbooks/release.md`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix reused, changed: docs/llms.txt, markdown reused, docs reused; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
